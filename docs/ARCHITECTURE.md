# Architecture

## Scope

HEX is a single-owner, self-hosted application for personal health data. Its responsibilities are:

1. Accept source exports through a manual upload and, later, an authenticated HTTP API.
2. Validate and preserve imported source documents.
3. Normalize supported records into a queryable local database.
4. Expose read APIs for the UI and other trusted clients.
5. Present trends and summaries without making the source data dependent on the UI.

The first integration target is HealthExport JSON. The importer should be designed around a reusable parsing pipeline so file uploads and API submissions follow the same validation and persistence path.

## Initial technology choices

| Area | Choice | Rationale |
|---|---|---|
| Backend | Go | One deployable service, good standard library, simple operations |
| Database | SQLite | Local, transactional, low operational overhead |
| Frontend | HTML, CSS, vanilla JavaScript | Avoid a build system and unnecessary runtime dependencies |
| Charts | Chart.js | Use only where charting adds value |
| Assets and migrations | `go:embed` | Keep deployment to a single binary |
| Reverse proxy | Nginx (deployment choice) | TLS termination and access-control integration |

Avoid microservices and background infrastructure until a concrete requirement justifies them.

## Import pipeline

The intended pipeline is:

```text
File upload / HTTP API
        |
        v
Input limits and request validation
        |
        v
Format detection and JSON decoding
        |
        v
Schema and semantic validation
        |
        v
Source-document fingerprinting
        |
        +------> Preserve original document
        |
        v
Normalize supported records
        |
        v
Transactional database write
        |
        v
Import result and query APIs
```

The parser and importer must not depend on the transport. A file upload and an API request containing the same document should produce the same import behavior.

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

Configuration should be external to the binary, with safe defaults and explicit validation. Runtime data should be owned by a dedicated service account and have restrictive filesystem permissions.

## HTTP API direction

Initial API surface, subject to implementation review:

- `POST /api/imports` — submit a source document.
- `GET /api/imports` — list import history.
- `GET /api/workouts` — query normalized workouts.

The health endpoint should expose service health without leaking personal data. API authentication is a deployment prerequisite before remote access; do not assume that a reverse proxy automatically protects every route.

## Frontend

Serve the UI from the Go application. Keep the initial interface small:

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

The preferred deployment is a single Go binary managed by systemd, with SQLite on local persistent storage. A reverse proxy may provide TLS and an additional access-control layer. The service should bind to loopback or a trusted private interface by default.

Backups must include both the database and source archive, be access-controlled, and have a documented restore procedure.
