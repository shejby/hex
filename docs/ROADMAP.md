# Roadmap

The roadmap is intentionally incremental. Each phase should leave the project in a working, reviewable state.

## 0. Foundation

- [x] Define project goals and technology direction.
- [x] Document architecture and privacy requirements.
- [x] Add Go module and minimal HTTP server.
- [x] Add health endpoint.
- [x] Add formatting, test, vet, and build checks in CI.
- [x] Add a Debian systemd installer for the single-binary service.
- [ ] Verify CI results and refine operational defaults.

## 1. Import foundation

- [x] Inspect and document the observed HealthExport JSON structure.
- [x] Add a version-tolerant full-export decoder and validation rules.
- [x] Enforce HTTP import request and file-size limits.
- [x] Configure a private runtime data directory.
- [x] Preserve accepted source documents by SHA-256 digest.
- [x] Add initial SQLite schema and versioned migrations.
- [x] Persist import history and return clear request errors.
- [x] Test identical-import idempotency using synthetic fixtures only.
- [x] Add the shared HTTP import endpoint.

## 2. Read API

- [x] List imports and their processing results.
- [x] List and filter normalized workouts.
- [x] Add workout detail and metric-series queries.
- [x] Add pagination and bounded date filters.
- [x] Ensure API responses never expose filesystem paths or secrets.

## 3. Profiles and goals

- [x] Add a local single-profile setup without authentication.
- [x] Persist profile preferences and running goals in SQLite.
- [x] Add a profile API and setup form.
- [x] Add a first-run profile and HealthExport connection flow with persisted completion state.
- [ ] Scope all records and API queries to a profile before multi-profile support.

## 4. Initial UI

- [x] Add a responsive static UI shell with HealthExport upload and service/build status.
- [x] Split the UI into Overview, Workouts, Import, and Settings views.
- [x] Show import history and status from read APIs.
- [x] Show a date-filterable, paginated workout list.
- [x] Show workout details.
- [x] Add weekly running goals, streaks, and a four-week moving average.
- [x] Keep the UI plain HTML/CSS/JavaScript without a frontend build pipeline.
- [x] Publish the UI as a separate archive with the backend release version.

## 5. Reliable self-hosting

- [ ] Add configuration validation and safe network defaults.
- [x] Provide a systemd deployment and installer.
- [x] Document optional Nginx LAN setup and reverse-proxy configuration.
- [ ] Document authentication requirements for remote access.
- [ ] Add database and source-archive backup/restore procedures.
- [ ] Add operational logging that excludes personal health data.

## 6. Expand carefully

- [ ] Evaluate additional health-data sources.
- [ ] Add derived metrics only when definitions and provenance are documented.
- [ ] Add export and interoperability options.
- [ ] Improve dashboards based on actual use.

## 7. Settings, navigation, and application UX

- [ ] Split Settings into clear, independently understandable sections, starting with Profile and HealthExport connection.
- [ ] Keep profile editing available after onboarding; profile setup must not become a one-time-only screen.
- [ ] Improve profile save feedback: clear saving, success, and error states; prevent ambiguous or stale confirmation messages.
- [ ] Improve HealthExport token lifecycle UX: generate/rotate, reveal the newly issued token once, make copy reliable, and clearly explain that the secret cannot be retrieved later.
- [ ] Improve the ingestion URL and Authorization header presentation and copy actions, including a usable manual-copy fallback when clipboard access is blocked.
- [ ] Improve overall navigation and routing so the selected view is preserved on reload; reloading the application must not unconditionally redirect to Overview/home.
- [ ] Ensure browser back/forward navigation and direct links stay in sync with the selected view.
- [ ] Keep Settings extensible for future preferences and integrations without returning to a single overloaded page.

## 8. In-application updates

- [ ] Design a safe, user-initiated update flow accessible from the UI.
- [ ] Show the installed version, available version, and release notes before applying an update.
- [ ] Provide clear update progress, success, and failure states, including recovery guidance.
- [ ] Reuse the existing verified release/checksum and installer update mechanisms rather than introducing an unaudited updater.
- [ ] Restrict update execution to a narrowly scoped, privileged operation; never expose arbitrary command execution through the UI or API.
- [ ] Preserve configuration and application data, and retain the installer invariant that `hex.service` is never removed or uninstalled, including on failed updates and rollback.
- [ ] Document update prerequisites, permissions, rollback behavior, and remote-access security implications.

## Release criteria

A feature is not complete until it has tests, documentation, and a privacy review. Public tests and examples must use independently fabricated data and must not reproduce values, timestamps, identifiers, or routes from real exports.
