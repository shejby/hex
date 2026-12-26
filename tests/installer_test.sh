#!/usr/bin/env bash
set -Eeuo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"

bash -n "$ROOT/install.sh" || {
  printf 'FAIL: installer has invalid Bash syntax\\n' >&2
  exit 1
}
bash -n "$ROOT/scripts/hex-update" || {
  printf 'FAIL: update helper has invalid Bash syntax\\n' >&2
  exit 1
}
grep -Fq 'PathExists=/run/hex-update/request' "$ROOT/deploy/hex-update.path" || {
  printf 'FAIL: update path unit must watch the fixed request path\\n' >&2
  exit 1
}
grep -Fq 'ExecStart=/usr/local/libexec/hex-update' "$ROOT/deploy/hex-update.service" || {
  printf 'FAIL: update service must run only the fixed helper\\n' >&2
  exit 1
}
grep -Fq 'ReadWritePaths=/opt/hex/data /run/hex-update' "$ROOT/deploy/hex.service" || {
  printf 'FAIL: HEX service must be allowed to create update requests\\n' >&2
  exit 1
}
grep -Fq 'install.sh' "$ROOT/.github/workflows/release.yml" || {
  printf 'FAIL: release workflow must publish the standalone installer\\n' >&2
  exit 1
}
grep -Fq 'hex-install.sh' "$ROOT/.github/workflows/release.yml" || {
  printf 'FAIL: release workflow must publish the versioned installer asset\\n' >&2
  exit 1
}
grep -Fq 'if [[ -f "$UI_DIR/index.html" && "$SKIP_UI" -eq 0 ]]; then' "$ROOT/install.sh" || {
  printf 'FAIL: installer must update an already-installed UI by default\\n' >&2
  exit 1
}
trap 'rm -rf "$TMP"' EXIT

# Load the actual helper functions from the single-file installer without
# executing its package installation or systemd deployment steps.
awk '/^hex_extract_release\(\)/ { capture=1 } /^log\(\)/ { exit } capture { print }' \
  "$ROOT/install.sh" > "$TMP/installer-functions.sh"
source "$TMP/installer-functions.sh"

# Permanent safety invariant: installer rollback must never uninstall the unit.
if grep -Eq 'rm[[:space:]].*SERVICE_FILE|systemctl[[:space:]]+disable[[:space:]]+hex\.service' "$ROOT/install.sh"; then
  printf 'FAIL: installer must never remove or disable hex.service\n' >&2
  exit 1
fi

fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
pass() { printf 'PASS: %s\n' "$*"; }

hex_is_upgrade 1 1 || fail "existing binary and unit should be treated as an upgrade"
if hex_is_upgrade 0 0; then fail "fresh install must not be treated as an upgrade"; fi
if hex_is_upgrade 1 0; then fail "missing previous unit must not trigger upgrade rollback"; fi
if hex_is_upgrade 0 1; then fail "missing previous binary must not trigger upgrade rollback"; fi
pass "only roll back when both previous binary and unit exist"

# Simulate a service that needs a few seconds to bind its health endpoint.
health_calls=0
curl() {
  health_calls=$((health_calls + 1))
  (( health_calls >= 3 ))
}
sleep() { :; }
hex_wait_for_health "http://127.0.0.1:8080/healthz" 5 || fail "health check should retry until ready"
[[ "$health_calls" -eq 3 ]] || fail "health check retry count"
pass "retry health endpoint while service starts"

curl() { return 1; }
if hex_wait_for_health "http://127.0.0.1:8080/healthz" 3; then
  fail "health check should fail after exhausting retries"
fi
pass "fail health check after retry limit"

# UI archives are independently packaged and contain only the expected static files.
mkdir -p "$TMP/ui-source/assets" "$TMP/ui-extracted"
printf '<!doctype html>synthetic UI\n' > "$TMP/ui-source/index.html"
printf 'body {}\n' > "$TMP/ui-source/assets/app.css"
printf 'console.log("synthetic");\n' > "$TMP/ui-source/assets/app.js"
printf 'console.log("analytics");\n' > "$TMP/ui-source/assets/analytics.js"
tar -czf "$TMP/ui.tar.gz" -C "$TMP/ui-source" index.html assets/app.css assets/app.js assets/analytics.js
hex_extract_ui "$TMP/ui.tar.gz" "$TMP/ui-extracted" || fail "extract valid UI archive"
hex_install_ui_files "$TMP/ui-extracted" "$TMP/www/hex"
cmp -s "$TMP/ui-source/index.html" "$TMP/www/hex/index.html" || fail "installed UI index"
cmp -s "$TMP/ui-source/assets/app.css" "$TMP/www/hex/assets/app.css" || fail "installed UI stylesheet"
cmp -s "$TMP/ui-source/assets/app.js" "$TMP/www/hex/assets/app.js" || fail "installed UI script"
cmp -s "$TMP/ui-source/assets/analytics.js" "$TMP/www/hex/assets/analytics.js" || fail "installed analytics script"
pass "extract and install separate UI archive"

mkdir -p "$TMP/ui-bad"
printf 'unexpected\n' > "$TMP/ui-bad/evil.txt"
tar -czf "$TMP/ui-bad.tar.gz" -C "$TMP/ui-bad" evil.txt
if hex_extract_ui "$TMP/ui-bad.tar.gz" "$TMP/ui-bad-out" 2>/dev/null; then
  fail "reject UI archive with unexpected paths"
fi
pass "reject unexpected UI archive paths"

hex_write_nginx_config "$TMP/nginx/sites-available/hex" "$TMP/nginx/sites-enabled/hex"
[[ -s "$TMP/nginx/sites-available/hex" && -L "$TMP/nginx/sites-enabled/hex" ]] || fail "create Nginx site and enabled symlink"
grep -Fq 'root /var/www/hex;' "$TMP/nginx/sites-available/hex" || fail "Nginx site static root"
grep -Fq 'proxy_pass http://127.0.0.1:8080;' "$TMP/nginx/sites-available/hex" || fail "Nginx API proxy"
grep -Fq 'access_log off;' "$TMP/nginx/sites-available/hex" || fail "privacy-safe Nginx access logging"
printf '# user-managed Nginx configuration\n' > "$TMP/nginx/sites-available/hex"
hex_write_nginx_config "$TMP/nginx/sites-available/hex" "$TMP/nginx/sites-enabled/hex"
grep -Fxq '# user-managed Nginx configuration' "$TMP/nginx/sites-available/hex" || fail "preserve existing Nginx configuration"
pass "create optional Nginx site without overwriting existing config"

mkdir -p "$TMP/source" "$TMP/extracted-root" "$TMP/extracted-prefix" "$TMP/bin"
printf '#!/bin/sh\necho synthetic-hex\n' > "$TMP/source/hex"
printf '[Unit]\nDescription=Synthetic HEX test unit\n' > "$TMP/source/hex.service"
printf '#!/bin/sh\\necho synthetic-update\\n' > "$TMP/source/hex-update"
printf '[Unit]\\nDescription=Synthetic update service\\n' > "$TMP/source/hex-update.service"
printf '[Path]\\nPathExists=/run/hex-update/request\\n' > "$TMP/source/hex-update.path"
printf 'd /run/hex-update 0730 root hex -\\n' > "$TMP/source/hex-update-tmpfiles.conf"
chmod 0755 "$TMP/source/hex" "$TMP/source/hex-update"

tar -czf "$TMP/root.tar.gz" -C "$TMP/source" hex hex.service hex-update hex-update.service hex-update.path hex-update-tmpfiles.conf
hex_extract_release "$TMP/root.tar.gz" "$TMP/extracted-root"
[[ -x "$HEX_EXTRACTED_BINARY" && -s "$HEX_EXTRACTED_SERVICE" ]] || fail "root-level archive extraction"
cmp -s "$TMP/source/hex" "$HEX_EXTRACTED_BINARY" || fail "root-level binary contents"
cmp -s "$TMP/source/hex-update" "$HEX_EXTRACTED_UPDATE_HELPER" || fail "root-level update helper"
pass "extract root-level release archive and update agent"

mkdir -p "$TMP/prefix/package"
cp "$TMP/source/hex" "$TMP/prefix/package/hex"
cp "$TMP/source/hex.service" "$TMP/prefix/package/hex.service"
cp "$TMP/source/hex-update" "$TMP/prefix/package/hex-update"
cp "$TMP/source/hex-update.service" "$TMP/prefix/package/hex-update.service"
cp "$TMP/source/hex-update.path" "$TMP/prefix/package/hex-update.path"
cp "$TMP/source/hex-update-tmpfiles.conf" "$TMP/prefix/package/hex-update-tmpfiles.conf"
tar -czf "$TMP/prefix.tar.gz" -C "$TMP/prefix" package
hex_extract_release "$TMP/prefix.tar.gz" "$TMP/extracted-prefix"
[[ -x "$HEX_EXTRACTED_BINARY" && -s "$HEX_EXTRACTED_SERVICE" ]] || fail "prefixed archive extraction"
cmp -s "$TMP/source/hex" "$HEX_EXTRACTED_BINARY" || fail "prefixed binary contents"
cmp -s "$TMP/source/hex-update" "$HEX_EXTRACTED_UPDATE_HELPER" || fail "prefixed update helper"
pass "extract prefixed release archive and update agent"

tar -czf "$TMP/legacy.tar.gz" -C "$TMP/source" hex hex.service
hex_extract_release "$TMP/legacy.tar.gz" "$TMP/extracted-legacy" || fail "legacy release archive should remain installable"
cmp -s "$TMP/source/hex" "$HEX_EXTRACTED_BINARY" || fail "legacy archive binary contents"
[[ -z "$HEX_EXTRACTED_UPDATE_HELPER" ]] || fail "legacy archive must not invent updater assets"
pass "retain compatibility with legacy release archives"

printf 'not a valid release archive\n' > "$TMP/invalid.tar.gz"
if hex_extract_release "$TMP/invalid.tar.gz" "$TMP/invalid-out" 2>/dev/null; then
  fail "reject archive without required files"
fi
pass "reject malformed archive"

hex_install_binary "$TMP/source/hex" "$TMP/bin/hex"
[[ -x "$TMP/bin/hex" && -s "$TMP/bin/hex" ]] || fail "installed binary executable"
cmp -s "$TMP/source/hex" "$TMP/bin/hex" || fail "installed binary differs from source"
pass "install and verify binary"

printf 'previous synthetic binary\n' > "$TMP/previous"
hex_restore_binary "$TMP/bin/hex" "$TMP/previous" 1
cmp -s "$TMP/previous" "$TMP/bin/hex" || fail "restore previous binary"
pass "restore previous binary after failed upgrade"

hex_install_binary "$TMP/source/hex" "$TMP/bin/hex"
hex_restore_binary "$TMP/bin/hex" "" 0
cmp -s "$TMP/source/hex" "$TMP/bin/hex" || fail "first-install binary should be retained"
pass "preserve first-install binary for diagnostics after failure"

printf '\nAll installer tests passed.\n'
