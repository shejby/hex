# Architecture

## Scope

HEX is a single-owner, self-hosted application for personal health data. Its responsibilities are:

1. Accept source exports through manual upload and a trusted HTTP API.
2. Validate and preserve imported source documents.
3. Normalize supported records into a queryable local database.
4. Expose read APIs for the UI and other trusted clients.
5. Present trends and summaries without making the source data dependent on the UI.

The first integration target is HealthExport JSON. The importer is transport-independent: file uploads and API submissions use the same decoder and persistence path.

## Initial technology choices

| Area | Choice | Rationale |
|---|---|---|
| Backend | Go | One deployable service, good standard library, simple operations |
| Database | SQLite | Local, transactional, low operational overhead |
| Frontend | HTML, CSS, vanilla JavaScript | Avoid a build system and unnecessary runtime dependencies |
| Charts | Chart.js | Use only where charting adds value |
| SQL migrations | `go:embed` | Keep schema migrations in the backend binary |\n| UI delivery | Version-matched static archive | Keep backend-only installs independent of Nginx |
| Reverse proxy | Nginx (deployment choice) | TLS termination and access-control integration |

Avoid microservices and background infrastructure until a concrete requirement justifies them.

## Import pipeline

```text
HTTP request
    |
    v
Content-Type and 16 MiB body limit
    |
    v
HealthExport JSON decoding and validation
    |
    v
SHA-256 source-document fingerprint
    |
    +------> Preserve exact original bytes in private archive
    |
    v
Transactional SQLite import and workout upsert
    |
    v
Minimal import result response
```

The parser and importer do not depend on the transport. A file upload and an API request containing the same document produce the same import behavior.

### HTTP import API

`POST /api/imports` accepts a HealthExport full-export JSON document with `Content-Type: application/json`.

- Maximum request body: 16 MiB.
- New document: `201 Created`.
- Previously imported identical document: `200 OK`, with `duplicate: true`.
- Invalid or unsupported document: `400 Bad Request`.
- Unsupported content type: `415 Unsupported Media Type`.
- Oversized document: `413 Request Entity Too Large`.
- Storage failure: generic `500 Internal Server Error`; internal filesystem/database details are not returned.

The response contains the import ID, SHA-256 digest, duplicate flag, and workout count. The service does not log request bodies or return health records, filesystem paths, or GPS data.

There is no built-in authentication yet. The default listener is loopback-only. Before binding to a network interface, protect every API route with an appropriately configured access-control layer.

### Source preservation

Keep an exact copy of each accepted source document in a private data directory, keyed by a cryptographic digest. Store metadata about the import in SQLite. This supports auditability and future reprocessing.

The archive and database are private runtime data. They must be outside the repository and excluded from backups or diagnostics that might be shared publicly.

### Idempotency and overlapping exports

- Identical source documents should not be processed as duplicate imports.
- Overlapping exports may contain records already seen in an earlier import.
- Stable source identifiers should be used for record identity when the source provides them.
- Updates to an existing record must be explicit and transactional.
- Import history should record whether records were inserted, updated, skipped, or rejected.

For overlapping exports, workouts are keyed by source name and source workout ID. A later accepted export updates the stored workout payload and time bounds while retaining the first import reference. Import history remains immutable.

## Storage layout

Linux runtime layout (current installer):

```text
/opt/hex/data/
  hex.db
  imports/
  backups/
```

The SQLite database and source archive are created with restrictive permissions. The archive is content-addressed by SHA-256 and stores the exact accepted source bytes. The database records import metadata and normalized workout records. Identical source documents are recognized by digest and return the original import record.

The data directory is configurable through `HEX_DATA_DIR`. It defaults to `./data`; under the systemd unit's `/opt/hex` working directory this resolves to `/opt/hex/data`.

## Build metadata\n\nRelease builds inject the semantic version (from the release tag), source commit SHA, and UTC build timestamp at link time. The binary prints these values with `--version`; `GET /metrics` exposes them as the Prometheus `hex_build_info` gauge. Local builds default to `dev`, `unknown`, and `unknown`.\n\n## Read API direction

- `GET /api/imports` — list import history.
- `GET /api/workouts` — query normalized workouts.

Read APIs must not expose filesystem paths or secrets and should use bounded pagination and date filters.

## Frontend

Serve the static UI from Nginx when the optional UI package is installed. Keep the backend independent of Nginx. The UI archive is versioned with the backend release and contains plain HTML, CSS, and JavaScript. The initial interface provides service/build status and HealthExport upload; workout history and charts wait for the read API.

- import status and history;
- workout list and detail;
- basic time-series and weekly summaries.

The UI must consume the same read APIs available to trusted clients. Avoid embedding personal data in static assets or build-time configuration.

## Privacy and security requirements

These are project requirements, not optional cleanup tasks:

1. Real exports and derived personal data must never be committed.
2. Public fixtures must be independently fabricated; never derive them from a real export.
3. Do not log request bodies, raw health records, access tokens, or GPS coordinates.
4. Apply request-size limits and strict input validation.
5. Use parameterized SQL and database transactions.
6. Keep the database, source archive, and backups outside the Git working tree.
7. Require authentication and TLS for remote access.
8. Keep secrets in runtime configuration, never in source control.
9. Review every test fixture and sample payload before a public push.
10. Treat screenshots, debug output, crash reports, and CI artifacts as potential data leaks.

## Deployment

The backend is a single Go binary managed by systemd, with SQLite on local persistent storage. The UI is an optional, separately packaged static archive served by Nginx from `/var/www/hex`; the proxy forwards API, health, and metrics requests to the loopback-only Go service. See [the Nginx deployment guide](deployment/nginx.md). The service should bind to loopback by default.

Backups must include both the database and source archive, be access-controlled, and have a documented restore procedure.
