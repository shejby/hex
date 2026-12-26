# In-application updates

HEX supports a manual, user-initiated update from **Settings → Updates**. It does not install updates automatically or run arbitrary commands supplied by the browser.

## Release discovery

The UI calls `GET /api/updates` only when the user selects **Check for updates**. The API reads the latest stable GitHub release for `shejby/hex` and returns:

- the installed build version;
- the latest stable release tag;
- whether the release is newer;
- release name, publication date, release notes, and official GitHub release URL.

Release notes are rendered as text, not trusted HTML. The API response is not cached.

## Applying an update

The browser sends an empty, same-origin `POST /api/updates`. The API does not accept a version, command, URL, or other user-controlled argument. It creates one fixed request marker at `/run/hex-update/request`.

A systemd path unit watches that marker and starts the dedicated root-owned `hex-update.service`. The HEX service can create the marker but cannot write update status or modify the helper:

- `/run/hex-update` is root-owned and group-writable by the `hex` group, without directory listing.
- `/var/lib/hex-update` and its status file are root-owned; the `hex` group has read-only access.
- `/usr/local/libexec/hex-update` and the updater systemd units are installed root-owned.
- The helper accepts no arguments. It always targets the latest stable official HEX release.

The helper downloads the release's standalone `hex-install.sh` and `checksums.txt`, verifies the installer's SHA-256 checksum, and invokes it with the resolved release tag. The existing installer then downloads and verifies the platform binary archive and, when the UI is installed, the matching UI archive. The installer remains the single implementation of deployment and upgrade behavior.

The updater service is a fixed systemd unit; no sudo rule, shell command endpoint, arbitrary executable path, or caller-selected version is exposed to the HEX web process.

## Progress and recovery

The privileged helper writes an atomic status document to `/var/lib/hex-update/status.json`. The API exposes it through `GET /api/updates/status`; the UI polls while the update is running. The status includes a state, target version, human-readable message, and update timestamp. Detailed diagnostics remain in the system journal:

```sh
systemctl status hex-update.service
journalctl -u hex-update.service
journalctl -u hex.service
```

The existing installer performs the service health check and restores the previous binary and service unit when an upgrade fails. It never removes or disables `hex.service`. On a first installation, files are retained for diagnosis rather than removed. Updater assets that existed before a failed upgrade are restored as well.

After a successful update, reload the UI to load the version-matched static assets. Manual installation and updating with the published `hex-install.sh` command remain supported.

## Requirements and security

- Debian or Ubuntu with systemd.
- The normal installer prerequisites (`curl`, `tar`, `sha256sum`, and `flock`); the updater reuses them and skips package-manager operations during an update.
- Network access to the GitHub API and official HEX release assets.
- The installer must have previously installed the updater helper and systemd path unit. Run the latest published installer once on an older installation to add them.

The same-origin check on the update POST is a CSRF mitigation, not user authentication. HEX still has no general authentication for its profile, import, workout, and other APIs. Keep the listener on loopback or protect the entire site with a trusted access-control layer before exposing it to a network. A person who can use the trusted HEX interface can request an update to the latest official release.

Updates are explicit: checking for a release never installs it, and installation happens only after the user confirms the action in the UI.
