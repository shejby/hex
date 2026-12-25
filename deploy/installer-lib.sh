#!/usr/bin/env bash
# Shared, independently testable primitives used by install.sh.
set -Eeuo pipefail

hex_extract_release() {
  local archive="$1"
  local destination="$2"
  local tmp binary_list service_list
  local -a binary_paths service_paths

  tmp="$(mktemp -d)"
  binary_list="$tmp/binary-paths.txt"
  service_list="$tmp/service-paths.txt"
  install -d -m 0700 "$destination"

  tar -tzf "$archive" | awk '
    { count=split($0, parts, "/"); if (parts[count] == "hex") print $0 }
  ' > "$binary_list"
  tar -tzf "$archive" | awk '
    { count=split($0, parts, "/"); if (parts[count] == "hex.service") print $0 }
  ' > "$service_list"

  mapfile -t binary_paths < "$binary_list"
  mapfile -t service_paths < "$service_list"
  if (( ${#binary_paths[@]} != 1 || ${#service_paths[@]} != 1 )); then
    rm -rf "$tmp"
    printf 'Release archive must contain exactly one HEX binary and one systemd unit.\n' >&2
    return 1
  fi

  HEX_EXTRACTED_BINARY_ENTRY="${binary_paths[0]}"
  HEX_EXTRACTED_SERVICE_ENTRY="${service_paths[0]}"
  case "$HEX_EXTRACTED_BINARY_ENTRY:$HEX_EXTRACTED_SERVICE_ENTRY" in
    /*:*|*:/ *|../*:*|*/../*:*|*:/../*|*:/../*|*:/..)
      rm -rf "$tmp"
      printf 'Release archive contains an unsafe path.\n' >&2
      return 1
      ;;
  esac

  if ! tar -xzf "$archive" -C "$destination" -- "$HEX_EXTRACTED_BINARY_ENTRY" "$HEX_EXTRACTED_SERVICE_ENTRY"; then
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
  chmod 0755 "$HEX_EXTRACTED_BINARY"
}

hex_install_binary() {
  local source="$1"
  local destination="$2"
  local temporary="${destination}.new.$$"

  [[ -f "$source" && -s "$source" ]] || {
    printf 'Source binary is missing or empty: %s\n' "$source" >&2
    return 1
  }
  install -o root -g root -m 0755 "$source" "$temporary"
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

hex_restore_binary() {
  local destination="$1"
  local backup="$2"
  local had_previous="$3"

  if [[ "$had_previous" == "1" ]]; then
    [[ -f "$backup" ]] || {
      printf 'Previous HEX binary backup is missing: %s\n' "$backup" >&2
      return 1
    }
    install -o root -g root -m 0755 "$backup" "$destination"
    [[ -s "$destination" && -x "$destination" ]] && cmp -s "$backup" "$destination"
  else
    # Keep a first-install binary in place after failure for diagnosis/retry.
    [[ -f "$destination" ]] && printf 'Preserving newly installed binary for diagnosis: %s\n' "$destination" >&2
  fi
}
