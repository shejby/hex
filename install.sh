#!/usr/bin/env bash
set -Eeuo pipefail

APP_NAME="hex"
APP_DIR="/opt/hex"
BIN_DIR="$APP_DIR/bin"
CONFIG_DIR="$APP_DIR/config"
DATA_DIR="$APP_DIR/data"
LOG_DIR="$APP_DIR/logs"
SERVICE_FILE="/etc/systemd/system/hex.service"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

log() {
  printf '[hex-install] %s\n' "$*"
}

die() {
  printf '[hex-install] ERROR: %s\n' "$*" >&2
  exit 1
}

if [[ "${EUID}" -ne 0 ]]; then
  die "Run this installer as root (for example: sudo ./install.sh)."
fi

command -v systemctl >/dev/null 2>&1 || die "systemd is required."
command -v go >/dev/null 2>&1 || die "Go 1.24 or newer is required to build HEX."

go_version="$(go env GOVERSION)"
go_version="${go_version#go}"
if [[ "$(printf '%s\n' "1.24" "$go_version" | sort -V | head -n1)" != "1.24" ]]; then
  die "Go 1.24 or newer is required; found $go_version."
fi

[[ -f "$SCRIPT_DIR/go.mod" ]] || die "Run this script from a HEX source checkout."
[[ -f "$SCRIPT_DIR/deploy/hex.service" ]] || die "Missing deploy/hex.service."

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

tmp_binary="$(mktemp "$BIN_DIR/.hex.XXXXXX")"
cleanup() {
  rm -f "$tmp_binary"
}
trap cleanup EXIT

log "Building HEX with $(go env GOVERSION)..."
(
  cd "$SCRIPT_DIR"
  go build -trimpath -ldflags="-s -w" -o "$tmp_binary" ./cmd/hex
)
install -o root -g root -m 0755 "$tmp_binary" "$BIN_DIR/hex"

install -o root -g root -m 0644 "$SCRIPT_DIR/deploy/hex.service" "$SERVICE_FILE"
systemctl daemon-reload
systemctl enable hex.service
systemctl restart hex.service

log "HEX is installed and enabled."
log "Check status with: systemctl status hex"
log "Health endpoint: http://127.0.0.1:8080/healthz"
log "Configuration: $ENV_FILE"
log "Persistent data directory: $DATA_DIR"
