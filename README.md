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

## Planned stack

- Go backend, distributed as a single binary.
- SQLite for application data.
- HTML, CSS, and vanilla JavaScript for the UI.
- Chart.js for visualizations where useful.
- SQL migrations embedded using `go:embed`; the UI is shipped as a separate version-matched static archive.
- Nginx or another trusted reverse proxy for TLS and access control.

These are initial design choices, not a promise to add every component immediately.

## Status

HEX can accept HealthExport full-export JSON through `POST /api/imports`. The endpoint applies a 16 MiB request limit, validates the export using the shared decoder, preserves the exact source document in the private archive, and indexes supported workouts in SQLite. Identical source documents return the original import record instead of being processed twice. The first static UI is available as a separate release archive and can be installed with the optional Nginx mode. It currently provides HealthExport upload and service/build status; workout history and charts depend on the upcoming read APIs.

See [Architecture](docs/ARCHITECTURE.md) and [Roadmap](docs/ROADMAP.md).

## Development

Requires Go 1.24 or newer and Make.

```sh
make fmt
make test
make vet
make build
```

Run the server:

```sh
go run ./cmd/hex
```

By default, HEX listens on `127.0.0.1:8080`. Set `HEX_ADDR` to override the listen address. Set `HEX_DATA_DIR` to change the runtime data directory; it defaults to `./data`. The health endpoint is available at `GET /healthz`. Build metadata is available through `GET /metrics` as the Prometheus gauge `hex_build_info`. Run `/opt/hex/bin/hex --version` to print the embedded version, commit, and build time. Release builds receive these values from GitHub Actions linker flags; local builds identify themselves as `dev`.

Import a HealthExport full-export file:

```sh
curl -X POST http://127.0.0.1:8080/api/imports \
  -H 'Content-Type: application/json' \
  --data-binary @health-export.json
```

A new import returns `201 Created`; an identical document returns `200 OK` with `duplicate: true`. The response contains only the import ID, SHA-256 digest, duplicate flag, and workout count. The endpoint does not log or return the submitted health data.

The default loopback binding is intentional: this initial server has no built-in authentication and must not be exposed directly to an untrusted network.

## Deployment on Debian 13

The repository includes a self-bootstrapping systemd installer for Debian 13 and Debian-based systems. It downloads a prebuilt, checksummed Linux release and installs it under `/opt/hex`, running the service as the unprivileged `hex` user. The server does not need Go, Git, or a compiler.

You can run it from a source checkout:

```sh
sudo bash ./install.sh
```

To also install the matching UI archive and configure Nginx:

```sh
sudo bash ./install.sh --add-ui
```

Or download the installer and run it without cloning the repository yourself:

```sh
curl -fsSL https://raw.githubusercontent.com/shejby/hex/main/install.sh -o install.sh
sudo bash install.sh
```

The installer downloads the latest stable tagged release for `linux/amd64` or `linux/arm64` and verifies its SHA-256 checksum before installing. Pin a release with `sudo HEX_VERSION=v0.2.0 bash install.sh`.

The installer is intended to be safe to re-run for both fresh installs and upgrades: it preserves `/opt/hex/config/hex.env` and application data. It verifies the new binary before replacing the old one and checks that the service starts successfully.

Useful commands:

```sh
systemctl status hex
journalctl -u hex -f
curl http://127.0.0.1:8080/healthz
```

The default environment file sets `HEX_ADDR=127.0.0.1:8080`. The data directory defaults to `/opt/hex/data` under the systemd working directory. Keep the service on loopback unless a trusted reverse proxy or private-network access control protects it.

Runtime data belongs under `/opt/hex/data`; it is not part of the Git checkout. Back it up separately. The default installer does not configure Nginx, TLS, firewall rules, or backups. The optional `--add-ui` mode installs Nginx if needed and creates a site configuration only when one does not already exist. See [the Nginx deployment guide](docs/deployment/nginx.md).

## Data and privacy

**Never commit personal health exports or data derived from them.** This includes JSON exports, database files, backups, logs, screenshots, workout samples, timestamps, identifiers, and GPS coordinates.

Tests and examples must use independently fabricated synthetic data. Do not create fixtures by editing, anonymizing, truncating, or copying real exports.

The application is intended to run on a trusted private network or behind an appropriately configured access-control layer. Do not expose an unauthenticated instance directly to the public internet.

## License

Apache License 2.0. See [LICENSE](LICENSE).
