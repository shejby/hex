# Backup and restore

HEX stores its SQLite database and the exact accepted HealthExport documents under
`/opt/hex/data` by default. The application configuration is separate, under
`/opt/hex/config/hex.env`. A usable backup must include **both** the database
and the source archive; keeping only the database loses the preserved originals.

## Create a consistent backup

The simplest reliable procedure is to stop HEX briefly so the database and
content-addressed source archive are captured from the same point in time.

Choose a backup destination on storage that is not the HEX data disk. The
example below creates a timestamped archive in `/mnt/backups`:

```sh
sudo install -d -m 0700 /mnt/backups
sudo systemctl stop hex
stamp=$(date -u +%Y%m%dT%H%M%SZ)
sudo tar --numeric-owner -czf "/mnt/backups/hex-$stamp.tar.gz" \
  -C /opt/hex data config/hex.env
sudo systemctl start hex
sudo systemctl is-active --quiet hex
```

If the tar command fails, start the service before investigating:

```sh
sudo systemctl start hex
```

Protect backup files as carefully as the live data. They contain personal
health records and may contain GPS routes. Restrict access to the backup
destination and encrypt it when it leaves the machine. Keep more than one
backup generation and store at least one copy on separate hardware.

Optionally record a checksum alongside each archive:

```sh
sha256sum /mnt/backups/hex-*.tar.gz
```

The example includes `hex.env` because it is needed to reproduce the service
configuration. It may contain secrets; do not upload it to public storage or
commit it to Git.

## Restore

Restore onto the same installation or a clean host with a compatible HEX
installation. Stop the service before replacing any live files.

```sh
sudo systemctl stop hex
sudo tar -xzf /mnt/backups/hex-YYYYMMDDTHHMMSSZ.tar.gz -C /opt/hex
sudo chown -R hex:hex /opt/hex/data
sudo systemctl start hex
sudo systemctl is-active hex
curl --fail http://127.0.0.1:8080/healthz
```

Replace the example archive name with the backup you intend to restore. If
restoring to a host where the `hex` service account or installation paths do
not exist yet, install HEX first and adapt ownership and paths to that host.

Restoring `config/hex.env` replaces the current configuration with the backed
up version. If you need to preserve current configuration, extract the archive
to a temporary directory and restore only its `data` directory.

## Recovery checklist

- Confirm the service starts and `/healthz` responds.
- Open the UI and confirm the profile and import history are present.
- Confirm workouts can be listed and opened.
- Keep the original backup until the restored instance has been checked.

A successful health endpoint only confirms that the HTTP service is responding;
it does not prove that every archived source document is readable. Periodically
perform a restore rehearsal on a separate machine or isolated data directory.
