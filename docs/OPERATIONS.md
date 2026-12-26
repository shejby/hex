# Operations and security

HEX is a single-owner application. Its default deployment is deliberately local-only; changing the listener address does not add authentication.

## Runtime configuration

The systemd installer creates `/opt/hex/config/hex.env` as a root-owned file readable by the `hex` group. It sets:

```sh
HEX_ADDR=127.0.0.1:8080
```

Supported settings:

| Variable | Default | Behavior |
|---|---|---|
| `HEX_ADDR` | `127.0.0.1:8080` | Listener host and port. Must be a valid `host:port` address with a decimal port from 1 to 65535. |
| `HEX_DATA_DIR` | `./data` | Runtime data directory. Relative values are resolved against the process working directory; use an absolute path for service deployments. |

Invalid configuration prevents startup with a clear error. A non-loopback listener (including `:8080`, `0.0.0.0:8080`, or a non-loopback hostname) produces a warning because HEX has no general API authentication.

Do not change `HEX_ADDR` to a LAN or public interface unless a trusted reverse proxy or equivalent access-control layer protects the **entire** application. The bearer token protects only `POST /api/ingest`; it does not protect profile settings, token management, manual imports, workout data, running statistics, or the update APIs. The same-origin check on an update request is only a CSRF mitigation, not authentication. See the [Nginx deployment guide](deployment/nginx.md) and [update security notes](UPDATES.md).

After changing `hex.env`, restart and verify the service:

```sh
sudo systemctl restart hex
sudo systemctl status hex
curl --fail http://127.0.0.1:8080/healthz
```

## Data directory and permissions

The installer uses `/opt/hex/data` by default. HEX resolves the configured path to an absolute path and requires the database and source-archive directories to be private: their permissions must not grant access to other users. The installer-owned data directory is `hex:hex` with mode `0750`; directories created below it are `0700`. The SQLite database and preserved source documents are written with mode `0600`.

For a custom data directory, create it before starting HEX and assign it to the service account. For example:

```sh
sudo install -d -o hex -g hex -m 0700 /srv/hex-data
```

Then set `HEX_DATA_DIR=/srv/hex-data` in `/opt/hex/config/hex.env`. Do not point HEX at a shared directory such as `/tmp`, a repository checkout, or a directory readable by unrelated users. HEX refuses storage directories with world permissions rather than silently changing the permissions of an existing shared directory.

Keep the configuration file and data directory outside Git. The environment file is separate from application data and may contain deployment-specific settings.

## Operational logs and privacy

HEX emits a small request log with only:

- HTTP method;
- registered route pattern (for example, `/api/workouts/{id}`, not the actual ID);
- response status;
- elapsed time in milliseconds.

It deliberately does not log the request URL or query string, client IP address, user-agent, referrer, headers, request or response bodies, source filenames, health measurements, workout IDs, or GPS coordinates. This is important because URLs, headers, and payloads can contain personal or secret values.

Startup, shutdown, and service errors are logged for operations. Internal storage errors returned to API clients are replaced with generic messages; diagnostics should be collected from the service journal and handled as sensitive operational data.

Useful commands:

```sh
sudo systemctl status hex
sudo journalctl -u hex --since today
sudo journalctl -u hex -f
```

Do not publish journal output, screenshots, crash reports, or support bundles without reviewing them for paths, configuration, tokens, and personal data.

## Backups and recovery

A backup must include both the SQLite database and the exact source archive. The documented stop-and-archive procedure, restore commands, and recovery checklist are in [Backup and restore](BACKUP_RESTORE.md). Keep backups encrypted and access-controlled, and periodically rehearse a restore on a separate machine or isolated data directory.
