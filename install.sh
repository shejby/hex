#!/usr/bin/env bash
set -Eeuo pipefail

APP_DIR="/opt/hex"
BIN_DIR="$APP_DIR/bin"
CONFIG_DIR="$APP_DIR/config"
DATA_DIR="$APP_DIR/data"
LOG_DIR="$APP_DIR/logs"
SERVICE_FILE="/etc/systemd/system/hex.service"
REPO_URL="${HEX_REPO_URL:-https://github.com/shejby/hex.git}"
REPO_REF="${HEX_REF:-main}"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
SOURCE_DIR=""
CLONE_DIR=""
TMP_BINARY=""

log() {
  printf '[hex-install] %s\\n' "$*"
}

die() {
  printf '[hex-install] ERROR: %s\\n' "$*" >&2
  exit 1
}

cleanup() {
  if [[ -n "$TMP_BINARY" ]]; then
    rm -f "$TMP_BINARY"
  fi
  if [[ -n "$CLONE_DIR" ]]; then
    rm -rf "$CLONE_DIR"
  fi
}
trap cleanup EXIT

if [[ "${EUID}" -ne 0 ]]; then
  die "Run this installer as root (for example: sudo bash install.sh)."
fi

command -v systemctl >/dev/null 2>&1 || die "systemd is required."

# This installer currently targets Debian and Debian-based systems.
if [[ ! -r /etc/os-release ]]; then
  die "Cannot identify the operating system; Debian 13 or a Debian-based system is required."
fi
. /etc/os-release
case "${ID:-}" in
  debian|ubuntu) ;;
  *) die "Unsupported operating system: ${PRETTY_NAME:-${ID:-unknown}}. Debian 13 is currently supported." ;;
esac
command -v apt-get >/dev/null 2>&1 || die "apt-get is required to install prerequisites."

# Install prerequisites even when the script is run outside a Git checkout.
log "Installing prerequisites (Git, Go, and CA certificates)..."
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends ca-certificates git golang-go

GO_BIN="$(command -v go || true)"
if [[ -x /usr/bin/go ]]; then
  GO_BIN="/usr/bin/go"
fi
[[ -n "$GO_BIN" ]] || die "Go could not be installed. Check apt output and try again."

go_version="$("$GO_BIN" env GOVERSION)"
go_version="${go_version#go}"
if [[ "$(printf '%s\\n' "1.24" "$go_version" | sort -V | head -n1)" != "1.24" ]]; then
  die "Go 1.24 or newer is required; found $go_version at $GO_BIN. Ensure this Debian release provides golang-go >= 1.24."
fi
log "Using Go $go_version ($GO_BIN)."

# A checkout is detected by its module and deployment unit. Otherwise clone
# the requested ref into a temporary directory (also supports curl | bash).
if [[ -f "$SCRIPT_DIR/go.mod" && -f "$SCRIPT_DIR/deploy/hex.service" ]]; then
  SOURCE_DIR="$SCRIPT_DIR"
  log "Using source checkout at $SOURCE_DIR"
else
  command -v git >/dev/null 2>&1 || die "Git is required to clone HEX."
  CLONE_DIR="$(mktemp -d -t hex-source.XXXXXX)"
  SOURCE_DIR="$CLONE_DIR/hex"
  log "No source checkout detected; cloning $REPO_URL ($REPO_REF)..."
  git clone --depth 1 --branch "$REPO_REF" "$REPO_URL" "$SOURCE_DIR"
fi

[[ -f "$SOURCE_DIR/go.mod" ]] || die "The source directory does not contain go.mod."
[[ -f "$SOURCE_DIR/deploy/hex.service" ]] || die "The source directory is missing deploy/hex.service."

if ! getent group hex >/dev/null; then
  groupadd --system hex
fi

if ! id hex >/dev/null 2>&1; then
  useradd --system --gid hex --home-dir "$APP_DIR" --no-create-home --shell /usr/sbin/nologin hex
fi

install -d -o root -g root -m 0755 "$APP_DIR" "$BIN_DIR"
install -d -o root -g hex -m 0750 "$CONFIG_DIR"
install -d -o hex -g hex -m 0750 "$DATA_DIR" "$LOG_DIR"

ENV_FILE="$CONFIG_DIR/hex.env"
if [[ ! -e "$ENV_FILE" ]]; then
  install -o root -g hex -m 0640 /dev/null "$ENV_FILE"
  cat > "$ENV_FILE" <<'EOF'
# HEX listens on loopback by default. Keep this unless you have a trusted
# reverse proxy or private-network access control in front of the service.
HEX_ADDR=127.0.0.1:8080
EOF
  chown root:hex "$ENV_FILE"
  chmod 0640 "$ENV_FILE"
  log "Created $ENV_FILE"
else
  log "Keeping existing $ENV_FILE"
fi

TMP_BINARY="$(mktemp "$BIN_DIR/.hex.XXXXXX")"
log "Building HEX..."
(
  cd "$SOURCE_DIR"
  "$GO_BIN" build -trimpath -ldflags="-s -w" -o "$TMP_BINARY" ./cmd/hex
)
install -o root -g root -m 0755 "$TMP_BINARY" "$BIN_DIR/hex"

install -o root -g root -m 0644 "$SOURCE_DIR/deploy/hex.service" "$SERVICE_FILE"
systemctl daemon-reload
systemctl enable hex.service
systemctl restart hex.service

log "HEX is installed and enabled."
log "Check status with: systemctl status hex"
log "Health endpoint: http://127.0.0.1:8080/healthz"
log "Configuration: $ENV_FILE"
log "Persistent data directory: $DATA_DIR"
