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
VERSION="${HEX_VERSION:-latest}"
API_URL="https://api.github.com/repos/$REPO/releases"
TMP_DIR=""
TMP_BINARY=""
BACKUP_BINARY=""
SERVICE_WAS_ACTIVE=0
SERVICE_FILE_SOURCE=""

log() { printf '[hex-install] %s\n' "$*"; }
die() { printf '[hex-install] ERROR: %s\n' "$*" >&2; exit 1; }

cleanup() {
  [[ -z "$TMP_DIR" ]] || rm -rf "$TMP_DIR"
}
trap cleanup EXIT

rollback() {
  local exit_code=$?
  if (( exit_code != 0 )) && [[ -n "$BACKUP_BINARY" && -f "$BACKUP_BINARY" ]]; then
    log "Installation failed; restoring previous binary."
    install -o root -g root -m 0755 "$BACKUP_BINARY" "$BIN_DIR/hex"
    if (( SERVICE_WAS_ACTIVE )); then
      systemctl restart hex.service || true
    fi
  fi
  exit "$exit_code"
}
trap rollback ERR

[[ "$EUID" -eq 0 ]] || die "Run as root: sudo bash install.sh"
command -v systemctl >/dev/null 2>&1 || die "systemd is required."
command -v curl >/dev/null 2>&1 || die "curl is required."
command -v sha256sum >/dev/null 2>&1 || die "sha256sum is required."
command -v tar >/dev/null 2>&1 || die "tar is required."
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
if [[ "$VERSION" == "latest" ]]; then
  RELEASE_JSON="$TMP_DIR/release.json"
  curl --fail --silent --show-error --location "$API_URL/latest" -o "$RELEASE_JSON"
  VERSION="$(sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' "$RELEASE_JSON" | head -n1)"
  [[ "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]] || die "Could not determine a valid latest release tag."
else
  [[ "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]] || die "HEX_VERSION must be a release tag such as v0.1.0."
fi

ASSET="hex-linux-$ASSET_ARCH.tar.gz"
BASE_URL="$RELEASE_BASE/$VERSION"
ARCHIVE="$TMP_DIR/$ASSET"
CHECKSUMS="$TMP_DIR/checksums.txt"
log "Downloading HEX $VERSION for linux/$ASSET_ARCH..."
curl --fail --silent --show-error --location "$BASE_URL/$ASSET" -o "$ARCHIVE"
curl --fail --silent --show-error --location "$BASE_URL/checksums.txt" -o "$CHECKSUMS"
(
  cd "$TMP_DIR"
  grep -E "^[a-fA-F0-9]{64}[[:space:]]+\*?$ASSET$" "$CHECKSUMS" > expected-checksum.txt || die "No checksum entry for $ASSET."
  sha256sum --check --status expected-checksum.txt || die "SHA-256 verification failed for $ASSET."
)
tar -tzf "$ARCHIVE" | grep -Fxq "hex" || die "Release archive does not contain the expected hex binary."
tar -xzf "$ARCHIVE" -C "$TMP_DIR" hex
[[ -s "$TMP_DIR/hex" ]] || die "Downloaded binary is empty."
chmod 0755 "$TMP_DIR/hex"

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

SERVICE_WAS_ACTIVE=0
if systemctl is-active --quiet hex.service 2>/dev/null; then SERVICE_WAS_ACTIVE=1; fi
if [[ -f "$BIN_DIR/hex" ]]; then
  BACKUP_BINARY="$TMP_DIR/hex.previous"
  cp -a "$BIN_DIR/hex" "$BACKUP_BINARY"
fi

TMP_BINARY="$BIN_DIR/.hex.new.$$"
install -o root -g root -m 0755 "$TMP_DIR/hex" "$TMP_BINARY"
mv -f "$TMP_BINARY" "$BIN_DIR/hex"

# The systemd unit is embedded in the binary release archive in future builds.
# Until then, preserve an existing unit and fail clearly on a brand-new host.
if [[ -f "$SERVICE_FILE" ]]; then
  log "Keeping existing systemd unit $SERVICE_FILE"
else
  die "No systemd unit exists yet. The release workflow must publish deploy/hex.service alongside the binary archive."
fi

systemctl daemon-reload
systemctl enable hex.service
systemctl restart hex.service
if ! systemctl is-active --quiet hex.service; then
  die "HEX did not become active after upgrade."
fi

BACKUP_BINARY=""
log "HEX $VERSION installed successfully."
log "Check status: systemctl status hex"
log "Health endpoint: http://127.0.0.1:8080/healthz"
log "Configuration: $ENV_FILE"
log "Persistent data: $DATA_DIR"
