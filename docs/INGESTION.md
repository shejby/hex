# HealthExport ingestion

HEX supports sending a HealthExport full-export JSON document to `POST /api/ingest` using HTTP Bearer authentication.

```http
POST /api/ingest
Authorization: Bearer <token>
Content-Type: application/json

<HealthExport full-export JSON>
```

## Create and rotate the token

The local UI can create a token through `POST /api/ingest-token`. The response contains the token once. Copy it into HealthExport's custom Authorization header configuration:

```text
Authorization: Bearer <token>
```

`GET /api/ingest-token` reports only whether a token is configured; it never returns the secret. `POST /api/ingest-token` rotates the token and immediately invalidates the previous one. `DELETE /api/ingest-token` revokes the active token.

Tokens are generated from 256 bits of cryptographic randomness. HEX stores only a SHA-256 digest, never the plaintext token. If the token is lost, rotate it and update HealthExport.

## Request behavior

- `POST /api/ingest` accepts `Content-Type: application/json` and a maximum 16 MiB request body.
- A new export returns `201 Created`; an identical export returns `200 OK` with `duplicate: true`.
- Missing, malformed, unknown, or revoked bearer tokens return `401 Unauthorized`.
- Invalid exports return `400 Bad Request`; unsupported media types return `415`; oversized exports return `413`.
- The token resolves to its profile before the normal import pipeline runs. Manual `POST /api/imports` remains available for the local UI.

## Security boundary

Treat the bearer token as a password: anyone who obtains it can submit data to the associated profile. Use HTTPS whenever HealthExport sends data across an untrusted network.

The bearer token protects only `POST /api/ingest`. The profile, token-management, manual-import, workout, and dashboard APIs are still intended for trusted local/LAN access and do not have general user authentication. Do not expose the whole HEX site to the public internet based on the ingestion token alone. Protect the rest of the site separately with a trusted access-control layer.

Do not log the Authorization header. The token is not part of the URL, so normal URL access logs do not include it. Avoid request/header debug logging in proxies and application middleware.
