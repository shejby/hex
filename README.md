# HEX

**Health data, under your control.**

HEX is a self-hosted application for importing, storing, processing, and exploring personal health data.

The goal is to make personal health data portable and useful without handing it to another hosted platform. HEX is designed for a single owner and a small, understandable deployment.

## Principles

- **Local-first:** the canonical data store lives on infrastructure you control.
- **Privacy by default:** real exports, measurements, identifiers, and location data never belong in the repository.
- **Import without lock-in:** preserve source data and make normalized data available for analysis.
- **Small operational footprint:** prefer a single Go service and SQLite over a distributed stack.
- **Inspectable:** use straightforward formats, explicit migrations, and documented behavior.

## Stack

- Go backend, distributed as a single binary.
- SQLite for application data.
- HTML, CSS, and vanilla JavaScript for the UI.
- SQL migrations embedded using `go:embed`; the UI is a separate version-matched release archive.
- Nginx or another trusted reverse proxy for TLS and access control.

## Status

HEX accepts HealthExport full-export JSON through both manual upload (`POST /api/imports`) and a Bearer-authenticated ingestion endpoint (`POST /api/ingest`). It streams uploads up to 512 MiB to private archive storage, preserves exact source documents, and indexes workouts incrementally in SQLite. The read API exposes paginated import history, filtered workout summaries, individual workout details, and a local running profile with editable goals. The static UI uses separate Overview, Workouts, Import, and Settings views. First use is a short profile and HealthExport connection flow; the profile form remains available later in Settings. The dashboard includes goal progress, a two-run streak threshold, and a four-week moving average.

See [Architecture](docs/ARCHITECTURE.md), [Roadmap](docs/ROADMAP.md), and [HealthExport ingestion](docs/INGESTION.md).

## Development

Requires Go 1.24 or newer and Make.

```sh
make fmt
make test
make vet
make build
```

Run the server with `go run ./cmd/hex`. By default it listens on `127.0.0.1:8080`; set `HEX_ADDR` to override the listener and `HEX_DATA_DIR` to change the runtime data directory.

### API

- `GET /healthz` — service health.
- `GET /metrics` — Prometheus build metadata.
- `POST /api/imports` — manual HealthExport full-export JSON import (512 MiB maximum; intended for trusted local UI access).
- `POST /api/ingest` — HealthExport import using `Authorization: Bearer <token>` (512 MiB maximum).
- `GET /api/ingest-token` — report whether a profile token is configured, without returning the secret.
- `POST /api/ingest-token` — rotate the profile's token; the new token is returned once.
- `POST /api/onboarding/complete` — mark the initial profile and connection flow complete.
- `DELETE /api/ingest-token` — revoke the profile's active token.
- `GET /api/imports?limit=50&offset=0` — paginated import history.
- `GET /api/workouts?limit=50&offset=0&from=<RFC3339>&to=<RFC3339>` — paginated workouts; optional inclusive start-time bounds.
- `GET /api/workouts/{id}` — workout detail including source metric series and route.
- `GET /api/running/summary` — timezone-aware weekly running totals, goals, streak, and rolling average.

List responses contain `items` and `page` (`limit`, `offset`, `total`). Page size defaults to 50 and is capped at 100. Read APIs never return source archive paths or internal storage errors.

The default loopback binding is intentional. The bearer token protects only `POST /api/ingest`; profile, token-management, manual-import, workout, and dashboard APIs still have no general user authentication. Do not expose the whole HEX site to an untrusted network without separately protecting it. Workout detail includes personal data, including GPS route when present.

## Deployment on Debian 13

The repository includes a self-bootstrapping systemd installer for Debian 13 and Debian-based systems. It downloads a prebuilt, checksummed Linux release and installs it under `/opt/hex`, running the service as the unprivileged `hex` user.

```sh
sudo bash ./install.sh
sudo bash ./install.sh --add-ui
```

The installer preserves `/opt/hex/config/hex.env` and application data. Pin a release with `sudo HEX_VERSION=v0.3.4 bash install.sh`. New installations also install a checksum-verified `/usr/local/bin/hex-update` command. Update HEX (and the UI too, if it is installed) with:

```sh
sudo hex-update
```

To update only the backend, use `sudo hex-update --no-ui`. Updates are explicit shell operations; the web application never runs privileged update commands.

For a fresh installation without a local checkout, download and verify the installer from the latest release:

```sh
curl -fsSLo /tmp/hex-install.sh https://github.com/shejby/hex/releases/latest/download/hex-install.sh
curl -fsSLo /tmp/hex-checksums.txt https://github.com/shejby/hex/releases/latest/download/checksums.txt
(cd /tmp && grep -E '^[a-fA-F0-9]{64}[[:space:]]+\\*?hex-install.sh
```sh
systemctl status hex
journalctl -u hex -f
curl http://127.0.0.1:8080/healthz
```

Runtime data belongs under `/opt/hex/data`; it is not part of the Git checkout. Back it up separately. The optional `--add-ui` mode installs Nginx and creates a site configuration only when one does not already exist. See [the Nginx deployment guide](docs/deployment/nginx.md).

## Data and privacy

**Never commit personal health exports or data derived from them.** This includes JSON exports, database files, backups, logs, screenshots, workout samples, timestamps, identifiers, and GPS coordinates.

Tests and examples must use independently fabricated synthetic data. Do not create fixtures by editing, anonymizing, truncating, or copying real exports.

Do not expose an unauthenticated instance directly to the public internet.

## License

Apache License 2.0. See [LICENSE](LICENSE).
 hex-checksums.txt > hex-installer-checksum.txt && sha256sum --check hex-installer-checksum.txt)
sudo bash /tmp/hex-install.sh --add-ui
```

Useful commands:

```sh
systemctl status hex
journalctl -u hex -f
curl http://127.0.0.1:8080/healthz
```

Runtime data belongs under `/opt/hex/data`; it is not part of the Git checkout. Back it up separately. The optional `--add-ui` mode installs Nginx and creates a site configuration only when one does not already exist. See [the Nginx deployment guide](docs/deployment/nginx.md).

## Data and privacy

**Never commit personal health exports or data derived from them.** This includes JSON exports, database files, backups, logs, screenshots, workout samples, timestamps, identifiers, and GPS coordinates.

Tests and examples must use independently fabricated synthetic data. Do not create fixtures by editing, anonymizing, truncating, or copying real exports.

Do not expose an unauthenticated instance directly to the public internet.

## License

Apache License 2.0. See [LICENSE](LICENSE).
