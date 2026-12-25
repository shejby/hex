#!/usr/bin/env bash
set -Eeuo pipefail

APP_DIR="/opt/hex"
BIN_DIR="$APP_DIR/bin"
CONFIG_DIR="$APP_DIR/config"
DATA_DIR="$APP_DIR/data"
LOG_DIR="$APP_DIR/logs"
SERVICE_FILE="/etc/systemd/system/hex.service"
REPO="shejby/hex"
RELEASE_BASE="https://github.com/$REPO/releases/download"
RELEASE_VERSION="${HEX_VERSION:-latest}"
API_URL="https://api.github.com/repos/$REPO/releases"
TMP_DIR=""
BACKUP_BINARY=""
BACKUP_SERVICE=""
SERVICE_WAS_ACTIVE=0
HAD_BINARY=0
HAD_SERVICE=0

log() { printf '[hex-install] %s\n' "$*"; }
die() { printf '[hex-install] ERROR: %s\n' "$*" >&2; exit 1; }

on_exit() {
  local status=$?
  if (( status != 0 )); then
    log "Installation failed; attempting to restore the previous installation."
    if (( HAD_BINARY )) && [[ -f "$BACKUP_BINARY" ]]; then
      install -o root -g root -m 0755 "$BACKUP_BINARY" "$BIN_DIR/hex"
    elif [[ -f "$BIN_DIR/hex" ]]; then
      rm -f "$BIN_DIR/hex"
    fi
    if (( HAD_SERVICE )) && [[ -f "$BACKUP_SERVICE" ]]; then
      install -o root -g root -m 0644 "$BACKUP_SERVICE" "$SERVICE_FILE"
    elif [[ -f "$SERVICE_FILE" ]]; then
      rm -f "$SERVICE_FILE"
    fi
    systemctl daemon-reload || true
    if (( SERVICE_WAS_ACTIVE )); then
      systemctl restart hex.service || true
    else
      systemctl stop hex.service >/dev/null 2>&1 || true
    fi
  fi
  [[ -z "$TMP_DIR" ]] || rm -rf "$TMP_DIR"
  exit "$status"
}
trap on_exit EXIT

[[ "$EUID" -eq 0 ]] || die "Run as root: sudo bash install.sh"
command -v systemctl >/dev/null 2>&1 || die "systemd is required."
[[ -r /etc/os-release ]] || die "Cannot identify operating system."
. /etc/os-release
[[ "${ID:-}" == debian || "${ID:-}" == ubuntu ]] || die "Debian/Ubuntu is required (found ${PRETTY_NAME:-unknown})."

log "Installing download and verification tools..."
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends ca-certificates curl coreutils tar

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ASSET_ARCH="amd64" ;;
  aarch64|arm64) ASSET_ARCH="arm64" ;;
  *) die "Unsupported architecture: $ARCH (supported: amd64, arm64)." ;;
esac

TMP_DIR="$(mktemp -d -t hex-install.XXXXXX)"
if [[ "$RELEASE_VERSION" == "latest" ]]; then
  RELEASE_JSON="$TMP_DIR/release.json"
  curl --fail --silent --show-error --location "$API_URL/latest" -o "$RELEASE_JSON"
  RELEASE_VERSION="$(sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' "$RELEASE_JSON" | head -n1)"
  [[ "$RELEASE_VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]] || die "Could not determine a valid latest release tag."
else
  [[ "$RELEASE_VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]] || die "HEX_VERSION must be a release tag such as v0.1.0."
fi

ASSET="hex-linux-$ASSET_ARCH.tar.gz"
BASE_URL="$RELEASE_BASE/$RELEASE_VERSION"
ARCHIVE="$TMP_DIR/$ASSET"
CHECKSUMS="$TMP_DIR/checksums.txt"
log "Downloading HEX $RELEASE_VERSION for linux/$ASSET_ARCH..."
curl --fail --silent --show-error --location "$BASE_URL/$ASSET" -o "$ARCHIVE"
curl --fail --silent --show-error --location "$BASE_URL/checksums.txt" -o "$CHECKSUMS"
(
  cd "$TMP_DIR"
  grep -E "^[a-fA-F0-9]{64}[[:space:]]+\*?$ASSET$" "$CHECKSUMS" > expected-checksum.txt || die "No checksum entry for $ASSET."
  sha256sum --check --status expected-checksum.txt || die "SHA-256 verification failed for $ASSET."
)
# Release archives have used both root-level and prefixed paths. Extract into
# a private staging directory and locate the two expected regular files by name.
EXTRACT_DIR="$TMP_DIR/extracted"
install -d -m 0700 "$EXTRACT_DIR"
tar -tzf "$ARCHIVE" | awk '
  { path=$0; sub(/^\\.\\//, "", path); if (path ~ /(^|\\/)hex$/) print path }
' > "$TMP_DIR/binary-paths.txt"
tar -tzf "$ARCHIVE" | awk '
  { path=$0; sub(/^\\.\\//, "", path); if (path ~ /(^|\\/)hex\\.service$/) print path }
' > "$TMP_DIR/service-paths.txt"
mapfile -t BINARY_PATHS < "$TMP_DIR/binary-paths.txt"
mapfile -t SERVICE_PATHS < "$TMP_DIR/service-paths.txt"
(( ${#BINARY_PATHS[@]} == 1 )) || die "Release archive must contain exactly one HEX binary (found ${#BINARY_PATHS[@]})."
(( ${#SERVICE_PATHS[@]} == 1 )) || die "Release archive must contain exactly one systemd unit (found ${#SERVICE_PATHS[@]})."
BINARY_ENTRY="${BINARY_PATHS[0]}"
SERVICE_ENTRY="${SERVICE_PATHS[0]}"
[[ "$BINARY_ENTRY" != *".."* && "$SERVICE_ENTRY" != *".."* ]] || die "Release archive contains an unsafe path."
tar -xzf "$ARCHIVE" -C "$EXTRACT_DIR" -- "$BINARY_ENTRY" "$SERVICE_ENTRY"
HEX_BINARY="$EXTRACT_DIR/$BINARY_ENTRY"
HEX_SERVICE="$EXTRACT_DIR/$SERVICE_ENTRY"
[[ -s "$HEX_BINARY" ]] || die "Downloaded binary is empty."
chmod 0755 "$HEX_BINARY"

if ! getent group hex >/dev/null; then groupadd --system hex; fi
if ! id hex >/dev/null 2>&1; then
  useradd --system --gid hex --home-dir "$APP_DIR" --no-create-home --shell /usr/sbin/nologin hex
fi

install -d -o root -g root -m 0755 "$APP_DIR" "$BIN_DIR"
install -d -o root -g hex -m 0750 "$CONFIG_DIR"
install -d -o hex -g hex -m 0750 "$DATA_DIR" "$LOG_DIR"
ENV_FILE="$CONFIG_DIR/hex.env"
if [[ ! -e "$ENV_FILE" ]]; then
  cat > "$ENV_FILE" <<'EOF'
# Keep HEX on loopback unless a trusted proxy or private access control protects it.
HEX_ADDR=127.0.0.1:8080
EOF
  chown root:hex "$ENV_FILE"
  chmod 0640 "$ENV_FILE"
  log "Created $ENV_FILE"
else
  log "Keeping existing $ENV_FILE"
fi

if systemctl is-active --quiet hex.service 2>/dev/null; then SERVICE_WAS_ACTIVE=1; fi
if [[ -f "$BIN_DIR/hex" ]]; then
  HAD_BINARY=1
  BACKUP_BINARY="$TMP_DIR/hex.previous"
  cp -a "$BIN_DIR/hex" "$BACKUP_BINARY"
fi
if [[ -f "$SERVICE_FILE" ]]; then
  HAD_SERVICE=1
  BACKUP_SERVICE="$TMP_DIR/hex.service.previous"
  cp -a "$SERVICE_FILE" "$BACKUP_SERVICE"
fi

install -o root -g root -m 0755 "$HEX_BINARY" "$BIN_DIR/.hex.new"
mv -f "$BIN_DIR/.hex.new" "$BIN_DIR/hex"
install -o root -g root -m 0644 "$HEX_SERVICE" "$SERVICE_FILE"

systemctl daemon-reload
systemctl enable hex.service
systemctl restart hex.service
if ! systemctl is-active --quiet hex.service; then
  die "HEX did not become active after installation."
fi
if ! curl --fail --silent --show-error --max-time 5 http://127.0.0.1:8080/healthz >/dev/null; then
  die "HEX service is active but its health endpoint did not respond."
fi

log "HEX $RELEASE_VERSION installed successfully."
log "Check status: systemctl status hex"
log "Health endpoint: http://127.0.0.1:8080/healthz"
log "Configuration: $ENV_FILE"
log "Persistent data: $DATA_DIR"
