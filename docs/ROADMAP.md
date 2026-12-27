# Roadmap

The roadmap is intentionally incremental. Each phase should leave the project in a working, reviewable state.

## 0. Foundation

- [x] Define project goals and technology direction.
- [x] Document architecture and privacy requirements.
- [x] Add Go module and minimal HTTP server.
- [x] Add health endpoint.
- [x] Add formatting, test, vet, and build checks in CI.
- [x] Add a Debian systemd installer for the single-binary service.
- [x] Verify CI results and refine operational defaults.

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
- [x] Rename the workout list to Activity log and show interactive GPS maps in activity details; defer heatmaps to a later iteration.
- [x] Show workout details.
- [x] Show interactive GPS route maps with start/finish markers; load map assets on demand and document tile-provider privacy and attribution.
- [x] Add weekly running goals, streaks, and a four-week moving average.
- [x] Keep the UI plain HTML/CSS/JavaScript without a frontend build pipeline.
- [x] Publish the UI as a separate archive with the backend release version.

## 5. Reliable self-hosting

- [x] Validate runtime configuration and use safe network defaults, including loopback-first listening and private storage permissions.
- [x] Provide a systemd deployment and installer.
- [x] Document optional Nginx LAN setup and reverse-proxy configuration.
- [x] Document authentication requirements and security implications for remote access.
- [x] Add database and source-archive backup/restore procedures.
- [x] Add privacy-safe operational logging that excludes request contents, identifiers, and personal health data.

## 6. Expand carefully

- [ ] Evaluate additional health-data sources.
- [ ] Add derived metrics only when definitions and provenance are documented.
  - [x] Add recovery readiness from sleep duration/stages, HRV, resting heart rate, and recent running load, with documented baselines, signal availability, confidence, and heuristic limitations.
- [ ] Add export and interoperability options.
  - [x] Add a documented, filtered workout-summary CSV export, with stable columns, date filters, and spreadsheet formula-injection mitigation.
- [x] Improve dashboards based on actual use (running overview, annual progress, dedicated Stats view, training history, and all-time records).

### Running analytics and statistics

- [x] Aggregate weekly/monthly/yearly running statistics in SQLite rather than loading every workout into application memory.
- [x] Cache monthly/yearly analytics and GPS-derived best efforts.
- [x] Precompute and warm analytics caches on service startup and after successful imports.
- [x] Lazy-load training analytics only when Stats is opened; retain results in page memory and invalidate after profile changes or successful imports.
- [x] Calculate GPS-based best efforts from 400 m through marathon distance, with route-quality filtering and distance interpolation.
- [x] Keep occasional inaccurate GPS samples from fragmenting otherwise valid route segments.
- [x] Add annual distance progress and configurable milestone intervals.
- [x] Show training history at monthly, quarterly, and yearly resolutions, with labelled distance Y-axes and profile-selected units.
- [x] Import sleep summaries, sleep-stage totals, daily HRV, and resting-heart-rate aggregates from HealthExport, including transactional storage and backfill of existing archives.
- [x] Show recovery readiness and sleep details in Overview, including SKIP/EASY/HARD/LONG guidance, confidence, signal availability, and sleep duration/stages in hours and minutes.
- [x] Suggest a conservative route distance from recent running history and current readiness; suppress the suggestion when history is insufficient or readiness recommends rest.
- [x] Move all-time records, best efforts, and training history into a dedicated Stats view; keep Overview focused on the current week and weekly distance.

## 7. Settings, navigation, and application UX

- [x] Split Settings into clear, independently understandable sections, starting with Profile and HealthExport connection.
- [x] Keep profile editing available after onboarding; profile setup must not become a one-time-only screen.
- [x] Improve profile save feedback: clear saving, success, and error states; prevent ambiguous or stale confirmation messages.
- [x] Improve HealthExport token lifecycle UX: generate/rotate, reveal the newly issued token once, make copy reliable, and clearly explain that the secret cannot be retrieved later.
- [x] Improve the ingestion URL and Authorization header presentation and copy actions, including a usable manual-copy fallback when clipboard access is blocked.
- [x] Improve overall navigation and routing so the selected view is preserved on reload; reloading the application must not unconditionally redirect to Overview/home.
- [x] Ensure browser back/forward navigation and direct links stay in sync with the selected view.
- [x] Keep Settings extensible for future preferences and integrations without returning to a single overloaded page.

## 8. In-application updates

- [x] Design a safe, user-initiated update flow accessible from the UI.
- [x] Show the installed version, available version, publication details, official release link, and release notes before applying an update.
- [x] Provide clear update progress, success, and failure states, including recovery guidance.
- [x] Reuse the existing verified release/checksum and installer update mechanisms rather than introducing an unaudited updater.
- [x] Restrict update execution to a narrowly scoped, privileged operation; never expose arbitrary command execution through the UI or API.
- [x] Preserve configuration and application data, and retain the installer invariant that `hex.service` is never removed or uninstalled, including on failed updates and rollback.
- [x] Document update prerequisites, permissions, rollback behavior, and remote-access security implications.

## Implementation and release status

Roadmap checkboxes indicate functionality merged into `main`, not necessarily included in a published release. Check the [GitHub Releases](https://github.com/shejby/hex/releases) page before assuming a feature is available in an installed version.

## Release criteria

A feature is not complete until it has tests, documentation, and a privacy review. Public tests and examples must use independently fabricated data and must not reproduce values, timestamps, identifiers, or routes from real exports.
