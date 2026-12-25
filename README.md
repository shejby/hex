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

HEX is at the foundation stage. The repository currently contains project documentation only; ingestion and the user interface have not yet been implemented.

See [Architecture](docs/ARCHITECTURE.md) and [Roadmap](docs/ROADMAP.md).

## Development

The project will use the Go toolchain. Once the first application package is added:

```sh
make test
make vet
make build
```

## Data and privacy

**Never commit personal health exports or data derived from them.** This includes JSON exports, database files, backups, logs, screenshots, workout samples, timestamps, identifiers, and GPS coordinates.

Tests and examples must use independently fabricated synthetic data. Do not create fixtures by editing, anonymizing, truncating, or copying real exports.

The application is intended to run on a trusted private network or behind an appropriately configured access-control layer. Do not expose an unauthenticated instance directly to the public internet.

## License

Apache License 2.0. See [LICENSE](LICENSE).
