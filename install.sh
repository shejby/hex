#!/usr/bin/env bash
set -Eeuo pipefail

APP_DIR="/opt/hex"
BIN_DIR="$APP_DIR/bin"
CONFIG_DIR="$APP_DIR/config"
DATA_DIR="$APP_DIR/data"
LOG_DIR="$APP_DIR/logs"
UI_DIR="/var/www/hex"
ADD_UI=0
SKIP_UI=0
SERVICE_FILE="/etc/systemd/system/hex.service"
REPO="shejby/hex"
RELEASE_BASE="https://github.com/$REPO/releases/download"
RELEASE_VERSION="${HEX_VERSION:-latest}"
API_URL="https://api.github.com/repos/$REPO/releases"
TMP_DIR=""
BACKUP_BINARY=""
BACKUP_SERVICE=""
BACKUP_UPDATE_HELPER=""
BACKUP_UPDATE_SERVICE=""
BACKUP_UPDATE_PATH=""
BACKUP_UPDATE_TMPFILES=""
SERVICE_WAS_ACTIVE=0
HAD_BINARY=0
HAD_SERVICE=0
IS_UPGRADE=0

for arg in "$@"; do
  case "$arg" in
    --add-ui) ADD_UI=1 ;;
    --no-ui) SKIP_UI=1 ;;
    -h|--help)
      printf "Usage: sudo bash install.sh [--add-ui] [--no-ui]\n"
      printf "  --add-ui  Install the UI on a fresh install.\n"
      printf "  --no-ui    Skip UI installation/update.\n"
      exit 0
      ;;
    *) printf "[hex-install] ERROR: Unknown argument: %s\n" "$arg" >&2; exit 2 ;;
  esac
done

# Self-contained installer helpers: this script has no companion-file dependency.
hex_extract_release() {
  local archive="$1"
  local destination="$2"
  local tmp binary_list service_list helper_list update_service_list update_path_list tmpfiles_list
  local -a binary_paths service_paths helper_paths update_service_paths update_path_paths tmpfiles_paths extract_entries

  tmp="$(mktemp -d)"
  binary_list="$tmp/binary-paths.txt"
  service_list="$tmp/service-paths.txt"
  helper_list="$tmp/helper-paths.txt"
  update_service_list="$tmp/update-service-paths.txt"
  update_path_list="$tmp/update-path-paths.txt"
  tmpfiles_list="$tmp/tmpfiles-paths.txt"
  install -d -m 0700 "$destination"

  tar -tzf "$archive" | awk '
    { count=split($0, parts, "/"); if (parts[count] == "hex") print $0 }
  ' > "$binary_list"
  tar -tzf "$archive" | awk '
    { count=split($0, parts, "/"); if (parts[count] == "hex.service") print $0 }
  ' > "$service_list"
  tar -tzf "$archive" | awk '{ count=split($0, parts, "/"); if (parts[count] == "hex-update") print $0 }' > "$helper_list"
  tar -tzf "$archive" | awk '{ count=split($0, parts, "/"); if (parts[count] == "hex-update.service") print $0 }' > "$update_service_list"
  tar -tzf "$archive" | awk '{ count=split($0, parts, "/"); if (parts[count] == "hex-update.path") print $0 }' > "$update_path_list"
  tar -tzf "$archive" | awk '{ count=split($0, parts, "/"); if (parts[count] == "hex-update-tmpfiles.conf") print $0 }' > "$tmpfiles_list"

  mapfile -t binary_paths < "$binary_list"
  mapfile -t service_paths < "$service_list"
  mapfile -t helper_paths < "$helper_list"
  mapfile -t update_service_paths < "$update_service_list"
  mapfile -t update_path_paths < "$update_path_list"
  mapfile -t tmpfiles_paths < "$tmpfiles_list"
  if (( ${#binary_paths[@]} != 1 || ${#service_paths[@]} != 1 )); then
    rm -rf "$tmp"
    printf 'Release archive must contain exactly one HEX binary and one systemd unit.\n' >&2
    return 1
  fi
  local update_asset_count=$(( ${#helper_paths[@]} + ${#update_service_paths[@]} + ${#update_path_paths[@]} + ${#tmpfiles_paths[@]} ))
  if (( update_asset_count != 0 && update_asset_count != 4 )); then
    rm -rf "$tmp"
    printf 'Release archive must contain either all or none of the HEX update agent files.\n' >&2
    return 1
  fi

  HEX_EXTRACTED_BINARY_ENTRY="${binary_paths[0]}"
  HEX_EXTRACTED_SERVICE_ENTRY="${service_paths[0]}"
  HEX_EXTRACTED_UPDATE_HELPER=""
  HEX_EXTRACTED_UPDATE_SERVICE=""
  HEX_EXTRACTED_UPDATE_PATH=""
  HEX_EXTRACTED_UPDATE_TMPFILES=""
  extract_entries=("$HEX_EXTRACTED_BINARY_ENTRY" "$HEX_EXTRACTED_SERVICE_ENTRY")
  if (( update_asset_count == 4 )); then
    HEX_EXTRACTED_UPDATE_HELPER="${helper_paths[0]}"
    HEX_EXTRACTED_UPDATE_SERVICE="${update_service_paths[0]}"
    HEX_EXTRACTED_UPDATE_PATH="${update_path_paths[0]}"
    HEX_EXTRACTED_UPDATE_TMPFILES="${tmpfiles_paths[0]}"
    extract_entries+=("$HEX_EXTRACTED_UPDATE_HELPER" "$HEX_EXTRACTED_UPDATE_SERVICE" "$HEX_EXTRACTED_UPDATE_PATH" "$HEX_EXTRACTED_UPDATE_TMPFILES")
  fi
  for entry in "${extract_entries[@]}"; do
    case "$entry" in
      /*|..|../*|*/..|*/../*)
        rm -rf "$tmp"
        printf 'Release archive contains an unsafe path.\n' >&2
        return 1
        ;;
    esac
  done

  if ! tar -xzf "$archive" -C "$destination" -- "${extract_entries[@]}"; then
    rm -rf "$tmp"
    return 1
  fi
  rm -rf "$tmp"

  HEX_EXTRACTED_BINARY="$destination/$HEX_EXTRACTED_BINARY_ENTRY"
  HEX_EXTRACTED_SERVICE="$destination/$HEX_EXTRACTED_SERVICE_ENTRY"
  [[ -f "$HEX_EXTRACTED_BINARY" && -s "$HEX_EXTRACTED_BINARY" ]] || {
    printf 'Extracted HEX binary is missing or empty.\n' >&2
    return 1
  }
  [[ -f "$HEX_EXTRACTED_SERVICE" && -s "$HEX_EXTRACTED_SERVICE" ]] || {
    printf 'Extracted HEX systemd unit is missing or empty.\n' >&2
    return 1
  }
  if [[ -n "$HEX_EXTRACTED_UPDATE_HELPER" ]]; then
    HEX_EXTRACTED_UPDATE_HELPER="$destination/$HEX_EXTRACTED_UPDATE_HELPER"
    HEX_EXTRACTED_UPDATE_SERVICE="$destination/$HEX_EXTRACTED_UPDATE_SERVICE"
    HEX_EXTRACTED_UPDATE_PATH="$destination/$HEX_EXTRACTED_UPDATE_PATH"
    HEX_EXTRACTED_UPDATE_TMPFILES="$destination/$HEX_EXTRACTED_UPDATE_TMPFILES"
    for required in "$HEX_EXTRACTED_UPDATE_HELPER" "$HEX_EXTRACTED_UPDATE_SERVICE" "$HEX_EXTRACTED_UPDATE_PATH" "$HEX_EXTRACTED_UPDATE_TMPFILES"; do
      [[ -f "$required" && -s "$required" ]] || {
        printf 'Extracted HEX update agent file is missing or empty.\n' >&2
        return 1
      }
    done
    chmod 0755 "$HEX_EXTRACTED_UPDATE_HELPER"
  fi
  chmod 0755 "$HEX_EXTRACTED_BINARY"
}

hex_install_update_agent() {
  [[ -n "$HEX_EXTRACTED_UPDATE_HELPER" ]] || return 0
  install -d -o root -g root -m 0755 /usr/local/libexec
  install -o root -g root -m 0750 "$HEX_EXTRACTED_UPDATE_HELPER" /usr/local/libexec/hex-update
  install -o root -g root -m 0644 "$HEX_EXTRACTED_UPDATE_SERVICE" /etc/systemd/system/hex-update.service
  install -o root -g root -m 0644 "$HEX_EXTRACTED_UPDATE_PATH" /etc/systemd/system/hex-update.path
  install -o root -g root -m 0644 "$HEX_EXTRACTED_UPDATE_TMPFILES" /etc/tmpfiles.d/hex-update.conf
  systemd-tmpfiles --create /etc/tmpfiles.d/hex-update.conf
}

hex_install_binary() {
  local source="$1"
  local destination="$2"
    local temporary="${destination}.new.${BASHPID}"

  [[ -f "$source" && -s "$source" ]] || {
    printf 'Source binary is missing or empty: %s\n' "$source" >&2
    return 1
  }
  install -m 0755 "$source" "$temporary"
  if [[ ! -s "$temporary" || ! -x "$temporary" ]] || ! cmp -s "$source" "$temporary"; then
    rm -f "$temporary"
    printf 'Staged HEX binary failed verification.\n' >&2
    return 1
  fi
  mv -f "$temporary" "$destination"
  if [[ ! -s "$destination" || ! -x "$destination" ]] || ! cmp -s "$source" "$destination"; then
    printf 'Installed HEX binary failed verification: %s\n' "$destination" >&2
    return 1
  fi
}

hex_is_upgrade() {
  [[ "$1" == "1" && "$2" == "1" ]]
}

hex_wait_for_health() {
  local url="$1"
  local attempts="${2:-20}"
  local attempt

  for (( attempt=1; attempt<=attempts; attempt++ )); do
    if curl --fail --silent --show-error --max-time 2 "$url" -o /dev/null 2>/dev/null; then
      return 0
    fi
    if (( attempt < attempts )); then
      sleep 1
    fi
  done
  return 1
}

hex_restore_binary() {
  local destination="$1"
  local backup="$2"
  local had_previous="$3"

  if [[ "$had_previous" == "1" ]]; then
    [[ -f "$backup" ]] || {
      printf 'Previous HEX binary backup is missing: %s\n' "$backup" >&2
      return 1
    }
    install -m 0755 "$backup" "$destination"
    [[ -s "$destination" && -x "$destination" ]] && cmp -s "$backup" "$destination"
  else
    # Keep a first-install binary in place after failure for diagnosis/retry.
    [[ -f "$destination" ]] && printf 'Preserving newly installed binary for diagnosis: %s\n' "$destination" >&2
  fi
}


hex_extract_ui() {
  local archive="$1"
  local destination="$2"
  local entries entry
  local -a paths
  install -d -m 0700 "$destination"

  entries="$(tar -tzf "$archive")" || return 1
  while IFS= read -r entry; do
    case "$entry" in
      index.html|assets/app.css|assets/app.js|assets/analytics.js) ;;
      *) printf 'UI archive contains an unexpected path: %s\n' "$entry" >&2; return 1 ;;
    esac
  done <<< "$entries"

  mapfile -t paths <<< "$entries"
  if (( ${#paths[@]} != 4 )); then
    printf "UI archive must contain exactly four files.\\n" >&2
    return 1
  fi
  for required in index.html assets/app.css assets/app.js assets/analytics.js; do
    if ! printf '%s\n' "${paths[@]}" | grep -Fxq "$required"; then
      printf 'UI archive is missing required file: %s\n' "$required" >&2
      return 1
    fi
  done

  tar -xzf "$archive" -C "$destination" -- index.html assets/app.css assets/app.js assets/analytics.js
  [[ -s "$destination/index.html" && -s "$destination/assets/app.css" && -s "$destination/assets/app.js" && -s "$destination/assets/analytics.js" ]]
}

hex_install_ui_files() {
  local source="$1"
  local destination="$2"
  [[ -s "$source/index.html" && -s "$source/assets/app.css" && -s "$source/assets/app.js" && -s "$source/assets/analytics.js" ]] || {
    printf 'Extracted HEX UI is incomplete.\n' >&2
    return 1
  }
  install -d -m 0755 "$destination" "$destination/assets"
  install -m 0644 "$source/index.html" "$destination/index.html"
  install -m 0644 "$source/assets/app.css" "$destination/assets/app.css"
  install -m 0644 "$source/assets/app.js" "$destination/assets/app.js"
  install -m 0644 "$source/assets/analytics.js" "$destination/assets/analytics.js"
}

hex_write_nginx_config() {
  local config_file="$1"
  local enabled_link="$2"
  install -d -m 0755 "$(dirname "$config_file")" "$(dirname "$enabled_link")"

  if [[ ! -e "$config_file" && ! -L "$config_file" ]]; then
    cat > "$config_file" <<'NGINX'
server {
    listen 80;
    server_name hex.local;

    # HEX logs safe route metadata itself; do not log request URLs or client IPs here.
    access_log off;

    root /var/www/hex;
    index index.html;

    client_max_body_size 512m;
    client_body_timeout 10m;

    location /api/ {
        proxy_request_buffering off;
        proxy_read_timeout 1h;
        proxy_send_timeout 1h;
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location = /healthz {
        proxy_pass http://127.0.0.1:8080/healthz;
    }

    location = /metrics {
        proxy_pass http://127.0.0.1:8080/metrics;
    }

    location / {
        try_files $uri $uri/ =404;
    }
}
NGINX
    chmod 0644 "$config_file"
  else
    printf 'Keeping existing Nginx configuration: %s\n' "$config_file"
  fi

  if [[ ! -e "$enabled_link" && ! -L "$enabled_link" ]]; then
    ln -s "$config_file" "$enabled_link"
  else
    printf 'Keeping existing Nginx enabled-site entry: %s\n' "$enabled_link"
  fi
}

log() { printf '[hex-install] %s\n' "$*"; }
die() { printf '[hex-install] ERROR: %s\n' "$*" >&2; exit 1; }

on_exit() {
  local status=$?
  if (( status != 0 )); then
    if (( IS_UPGRADE )); then
      log "Upgrade failed; restoring the previous installation."
      if ! hex_restore_binary "$BIN_DIR/hex" "$BACKUP_BINARY" 1; then
        log "WARNING: could not restore the previous binary; inspect $BIN_DIR/hex and $BACKUP_BINARY"
      fi
      install -o root -g root -m 0644 "$BACKUP_SERVICE" "$SERVICE_FILE"
      [[ -z "$BACKUP_UPDATE_HELPER" ]] || install -o root -g root -m 0750 "$BACKUP_UPDATE_HELPER" /usr/local/libexec/hex-update
      [[ -z "$BACKUP_UPDATE_SERVICE" ]] || install -o root -g root -m 0644 "$BACKUP_UPDATE_SERVICE" /etc/systemd/system/hex-update.service
      [[ -z "$BACKUP_UPDATE_PATH" ]] || install -o root -g root -m 0644 "$BACKUP_UPDATE_PATH" /etc/systemd/system/hex-update.path
      [[ -z "$BACKUP_UPDATE_TMPFILES" ]] || install -o root -g root -m 0644 "$BACKUP_UPDATE_TMPFILES" /etc/tmpfiles.d/hex-update.conf
      systemd-tmpfiles --create /etc/tmpfiles.d/hex-update.conf >/dev/null 2>&1 || true
      systemctl daemon-reload || true
      systemctl restart hex-update.path >/dev/null 2>&1 || true
      if (( SERVICE_WAS_ACTIVE )); then
        systemctl restart hex.service || true
      else
        systemctl stop hex.service >/dev/null 2>&1 || true
      fi
    else
      log "First installation failed. Leaving the binary and systemd unit in place for diagnosis."
      log "No rollback or service removal will be attempted."
    fi
  fi
  if (( status != 0 )); then
    if [[ -n "$TMP_DIR" && -d "$TMP_DIR" ]]; then
      log "Diagnostic files preserved in: $TMP_DIR"
    fi
  elif [[ -n "$TMP_DIR" ]]; then
    rm -rf "$TMP_DIR"
  fi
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
if [[ "${HEX_INSTALLER_SKIP_PREREQS:-0}" != "1" ]]; then
  apt-get update
  apt-get install -y --no-install-recommends ca-certificates curl coreutils tar util-linux
else
  for tool in curl sha256sum tar flock; do
    command -v "$tool" >/dev/null 2>&1 || die "Required update tool is missing: $tool"
  done
fi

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
# Extract the verified release archive using the tested helper. It accepts
# root-level and prefixed archive paths, and rejects ambiguous or unsafe entries.
EXTRACT_DIR="$TMP_DIR/extracted"
hex_extract_release "$ARCHIVE" "$EXTRACT_DIR"
HEX_BINARY="$HEX_EXTRACTED_BINARY"
HEX_SERVICE="$HEX_EXTRACTED_SERVICE"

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
if hex_is_upgrade "$HAD_BINARY" "$HAD_SERVICE"; then
  IS_UPGRADE=1
  [[ ! -f /usr/local/libexec/hex-update ]] || { BACKUP_UPDATE_HELPER="$TMP_DIR/hex-update.previous"; cp -a /usr/local/libexec/hex-update "$BACKUP_UPDATE_HELPER"; }
  [[ ! -f /etc/systemd/system/hex-update.service ]] || { BACKUP_UPDATE_SERVICE="$TMP_DIR/hex-update.service.previous"; cp -a /etc/systemd/system/hex-update.service "$BACKUP_UPDATE_SERVICE"; }
  [[ ! -f /etc/systemd/system/hex-update.path ]] || { BACKUP_UPDATE_PATH="$TMP_DIR/hex-update.path.previous"; cp -a /etc/systemd/system/hex-update.path "$BACKUP_UPDATE_PATH"; }
  [[ ! -f /etc/tmpfiles.d/hex-update.conf ]] || { BACKUP_UPDATE_TMPFILES="$TMP_DIR/hex-update-tmpfiles.previous"; cp -a /etc/tmpfiles.d/hex-update.conf "$BACKUP_UPDATE_TMPFILES"; }
fi

hex_install_binary "$HEX_BINARY" "$BIN_DIR/hex"
log "Installed binary verified: $(sha256sum "$BIN_DIR/hex" | awk '{print $1}')"
install -o root -g root -m 0644 "$HEX_SERVICE" "$SERVICE_FILE"
hex_install_update_agent

systemctl daemon-reload
if [[ -n "$HEX_EXTRACTED_UPDATE_HELPER" || -f /etc/systemd/system/hex-update.path ]]; then
  systemctl enable --now hex-update.path
fi
systemctl enable hex.service
systemctl restart hex.service
if ! systemctl is-active --quiet hex.service; then
  die "HEX did not become active after installation."
fi
if ! hex_wait_for_health http://127.0.0.1:8080/healthz 20; then
  log "Health check failed. Recent service journal:"
  journalctl -u hex.service -n 40 --no-pager >&2 || true
  die "HEX service did not pass its health check."
fi

log "HEX $RELEASE_VERSION installed successfully."

if [[ -f "$UI_DIR/index.html" && "$SKIP_UI" -eq 0 ]]; then
  ADD_UI=1
fi

if (( ADD_UI )); then
  UI_ASSET="hex-ui-$RELEASE_VERSION.tar.gz"
  UI_ARCHIVE="$TMP_DIR/$UI_ASSET"
  log "Downloading matching HEX UI $RELEASE_VERSION..."
  curl --fail --silent --show-error --location "$BASE_URL/$UI_ASSET" -o "$UI_ARCHIVE"
  (
    cd "$TMP_DIR"
    grep -E "^[a-fA-F0-9]{64}[[:space:]]+\*?$UI_ASSET$" "$CHECKSUMS" > expected-ui-checksum.txt || die "No checksum entry for $UI_ASSET."
    sha256sum --check --status expected-ui-checksum.txt || die "SHA-256 verification failed for $UI_ASSET."
  )
  UI_EXTRACT_DIR="$TMP_DIR/ui-extracted"
  hex_extract_ui "$UI_ARCHIVE" "$UI_EXTRACT_DIR"
  hex_install_ui_files "$UI_EXTRACT_DIR" "$UI_DIR"

  log "Ensuring Nginx is installed for the optional UI..."
  if ! command -v nginx >/dev/null 2>&1; then
    apt-get update
    apt-get install -y --no-install-recommends nginx
  fi
  hex_write_nginx_config /etc/nginx/sites-available/hex /etc/nginx/sites-enabled/hex
  nginx -t
  systemctl enable nginx
  if systemctl is-active --quiet nginx; then
    systemctl reload nginx
  else
    systemctl start nginx
  fi
  log "UI installed in $UI_DIR; Nginx site is /etc/nginx/sites-available/hex"
  log "Edit server_name in the Nginx site for your LAN hostname."
fi

log "Check status: systemctl status hex"
log "Health endpoint: http://127.0.0.1:8080/healthz"
log "Configuration: $ENV_FILE"
log "Persistent data: $DATA_DIR"
