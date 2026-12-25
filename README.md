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
- Embedded static assets and SQL migrations using `go:embed`.
- Nginx or another trusted reverse proxy for TLS and access control.

These are initial design choices, not a promise to add every component immediately.

## Status

The Go service skeleton and first HealthExport import decoder are in place. The decoder validates the full-export envelope and workout time bounds; persistence, import APIs, and the UI are still to come.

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

By default, HEX listens on `127.0.0.1:8080`. Set `HEX_ADDR` to override the listen address. The health endpoint is available at `GET /healthz`.

The default loopback binding is intentional: this initial server has no authentication and must not be exposed directly to an untrusted network.

## Deployment on Debian 13

The repository includes a self-bootstrapping systemd installer for Debian 13 and Debian-based systems. It downloads a prebuilt, checksummed Linux release and installs it under `/opt/hex`, running the service as the unprivileged `hex` user. The server does not need Go, Git, or a compiler.

You can run it from a source checkout:

```sh
sudo bash ./install.sh
```

Or download the installer and run it without cloning the repository yourself:

```sh
curl -fsSL https://raw.githubusercontent.com/shejby/hex/main/install.sh -o install.sh
mkdir -p deploy
curl -fsSL https://raw.githubusercontent.com/shejby/hex/main/deploy/installer-lib.sh -o deploy/installer-lib.sh
sudo bash install.sh
```

The installer downloads the latest stable tagged release for `linux/amd64` or `linux/arm64` and verifies its SHA-256 checksum before installing. Pin a release with `sudo HEX_VERSION=v0.1.0 bash install.sh`.

The installer is intended to be safe to re-run for both fresh installs and upgrades: it preserves `/opt/hex/config/hex.env` and application data. It verifies the new binary before replacing the old one and checks that the service starts successfully.

Useful commands:

```sh
systemctl status hex
journalctl -u hex -f
curl http://127.0.0.1:8080/healthz
```

The default environment file sets `HEX_ADDR=127.0.0.1:8080`. Edit `/opt/hex/config/hex.env` to change it, then run `sudo systemctl restart hex`. Keep the service on loopback unless a trusted reverse proxy or private-network access control protects it.

Runtime data belongs under `/opt/hex/data`; it is not part of the Git checkout. Back it up separately. The installer does not configure Nginx, TLS, firewall rules, or backups.

## Data and privacy

**Never commit personal health exports or data derived from them.** This includes JSON exports, database files, backups, logs, screenshots, workout samples, timestamps, identifiers, and GPS coordinates.

Tests and examples must use independently fabricated synthetic data. Do not create fixtures by editing, anonymizing, truncating, or copying real exports.

The application is intended to run on a trusted private network or behind an appropriately configured access-control layer. Do not expose an unauthenticated instance directly to the public internet.

## License

Apache License 2.0. See [LICENSE](LICENSE).
