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
| SQL migrations | `go:embed` | Keep schema migrations in the backend binary |
| UI delivery | Version-matched static archive | Keep backend-only installs independent of Nginx |
| Reverse proxy | Nginx (deployment choice) | TLS termination and access-control integration |

Avoid microservices and background infrastructure until a concrete requirement justifies them.

## Profiles and goals

HEX starts with one local profile and deliberately has no login or account authentication. The profile is stored in SQLite with a stable numeric ID; imports and workouts carry a profile ID so future multi-profile support can be added without redesigning the core records. The initial UI edits the local profile through `GET /api/profile` and `PUT /api/profile`. The initial profile stores display name, running focus, distance unit, IANA timezone, weekly run count goal, weekly distance goal, and annual distance goal. The first profile is created automatically as ID 1. Its onboarding state is persisted separately from profile edits: first use presents profile setup, then an optional HealthExport connection step. Existing installations with a named profile are marked as already onboarded by migration; profile preferences remain editable in Settings.

The API is still intended for trusted local access only. Profile IDs are not an authentication or authorization boundary.

## Import pipeline

```text
HTTP request
    |
    v
Content-Type and 512 MiB body limit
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

- Maximum request body: 512 MiB.
- New document: `201 Created`.
- Previously imported identical document: `200 OK`, with `duplicate: true`.
- Invalid or unsupported document: `400 Bad Request`.
- Unsupported content type: `415 Unsupported Media Type`.
- Oversized document: `413 Request Entity Too Large`.
- Storage failure: generic `500 Internal Server Error`; internal filesystem/database details are not returned.

The response contains the import ID, SHA-256 digest, duplicate flag, and workout count. The service does not log request bodies or return filesystem paths.

### Read API

All list endpoints return an `items` array and a `page` object containing `limit`, `offset`, and `total`. The default page size is 50; the maximum is 100.

- `GET /api/imports?limit=50&offset=0` — newest imports first. Returns import metadata only, never archive paths or source contents.
- `GET /api/workouts?limit=50&offset=0&from=<RFC3339>&to=<RFC3339>` — workouts ordered newest first. Date bounds are optional and inclusive, and apply to workout start time.
- `GET /api/workouts/{id}` — one workout including its source-provided metric series, events, heart-rate data, and route.

Invalid pagination or date bounds return `400 Bad Request`; missing workout IDs return `404 Not Found`. Read failures return a generic error without database details. The detail endpoint intentionally returns personal workout data, so it must remain behind the same access controls as imports.

There is no built-in authentication yet. The default listener is loopback-only. Before binding to a network interface, protect every API route with an appropriately configured access-control layer.

### Source preservation and idempotency

Keep an exact copy of each accepted source document in a private data directory, keyed by a cryptographic digest. Store metadata about the import in SQLite. This supports auditability and future reprocessing.

- Identical source documents are recognized by digest.
- Overlapping exports may contain records already seen in an earlier import.
- Stable source identifiers are used for record identity.
- Updates to an existing record are transactional; import history remains immutable.

## Storage layout

Linux runtime layout:

```text
/opt/hex/data/
  hex.db
  imports/
```

The database and source archive are private runtime data, outside the repository. The archive is content-addressed by SHA-256 and stores exact accepted source bytes. The database and source files use mode `0600`; storage directories must not grant access to other users. Backups are stored separately and include both the database and source archive; see [Backup and restore](BACKUP_RESTORE.md).

## Build metadata

Release builds inject semantic version, source commit SHA, and UTC build timestamp at link time. The binary prints these values with `--version`; `GET /metrics` exposes them as the Prometheus `hex_build_info` gauge.

## Frontend

Serve the static UI from Nginx when the optional UI package is installed. The UI consumes the same read APIs available to trusted clients. Avoid embedding personal data in static assets or build-time configuration.

## Privacy and security requirements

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

## Deployment and runtime configuration

The backend is a single Go binary managed by systemd, with SQLite on local persistent storage. The UI is an optional, separately packaged static archive served by Nginx from `/var/www/hex`; the proxy forwards API, health, and metrics requests to the Go service. The default listener is `127.0.0.1:8080`. Listener and data-directory environment variables are validated at startup, and non-loopback listeners produce a warning because the API has no general authentication. See [Operations](OPERATIONS.md) and [the Nginx deployment guide](deployment/nginx.md).

Backups must include both the database and source archive, be access-controlled, and have a documented restore procedure. The operational request log records only method, route template, response status, and duration; it omits URLs, query strings, client addresses, headers, and request/response bodies.
