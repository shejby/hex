# Settings experience

This document captures the settings UI shown in the 26 December 2026 design reference and the intended follow-up improvements. The reference is a visual input only; it must not be committed because screenshots can contain personal profile details or active connection information.

## Goals

- Keep Settings focused and easy to scan instead of stacking every configuration panel into one long page.
- Preserve the first-run onboarding flow: create the local profile first, optionally connect HealthExport, then enter the main app.
- Make the same profile editable later from Settings.
- Make saving state and token lifecycle obvious, including failure and clipboard fallback behavior.
- Keep the implementation dependency-free: plain HTML, CSS, and JavaScript.

## Settings information architecture

Settings is a collection of focused sections. The initial sections are:

1. **Profile** — name, distance unit, timezone, weekly run goal, weekly distance goal, and annual distance goal.
2. **HealthExport connection** — connection status, ingestion endpoint, Bearer token generation/rotation, copy actions, and revocation.

The layout should make the active section clear and show only that section's panel. Keep the structure extensible for future settings without adding empty placeholder panels.

## Profile editing and save experience

- Keep the profile form available after onboarding.
- Present a clear saved / unsaved / saving / error state.
- Detect edits and mark the form as unsaved; do not claim changes are saved before the API confirms success.
- Disable duplicate submissions while a save is in progress.
- On success, show a concise confirmation and return the form to its saved state.
- On failure, retain the user's edits and show an actionable error.
- Keep labels, field grouping, validation, and responsive layout accessible on desktop and mobile.
- Do not redirect an established user back into onboarding after a normal profile edit.

## HealthExport token experience

- Show whether a token is configured without ever returning or displaying the stored secret.
- Explain that a newly generated token is shown only once and that rotating it invalidates the previous token immediately.
- Require explicit confirmation before rotation or revocation.
- During generation/rotation/revocation, disable conflicting actions and show progress.
- After generation, display the ingestion URL and complete `Authorization: Bearer …` header in selectable, wrapping text.
- Give URL and header separate copy controls and feedback that identifies exactly what was copied.
- Use the Clipboard API when available. If it is unavailable or denied, provide a usable manual-selection fallback (select the relevant text and explain how to copy it); do not report a copy as successful when it failed.
- Keep the one-time token visible until the user leaves the section or explicitly dismisses it; never persist it in local storage, profile data, logs, or analytics.
- After revocation, hide any previously revealed credential and refresh connection status.
- Keep onboarding's connection step consistent with the Settings connection section.

## Security and privacy constraints

- The API stores only a token hash. The plaintext token is returned only by the create/rotate operation.
- Never include real tokens, personal profile values, HealthExport exports, workout data, or identifying screenshots in the repository.
- Do not add a general login/authentication claim: the Bearer token protects ingestion only, not the rest of the local UI/API.
- Preserve the loopback-first deployment and existing installer/service behavior.

## Acceptance checklist

- [x] Settings has distinct Profile and HealthExport connection sections; only the selected section is visible.
- [x] Profile values load from the existing profile API and remain editable after onboarding.
- [x] Profile save feedback distinguishes saved, unsaved, saving, and error states.
- [x] Failed saves retain edits and can be retried.
- [x] Token status does not expose a secret.
- [x] Generate/rotate and revoke actions are guarded, have progress feedback, and refresh status.
- [x] Newly generated URL and header are selectable and have independent copy feedback.
- [x] Clipboard denial has a functional manual-copy fallback.
- [x] Onboarding and Settings use consistent token instructions and behavior.
- [x] Responsive and keyboard-accessible behavior is retained.
- [ ] Tests use synthetic data only; no personal health data is added.


## Navigation and direct links

The selected application view is represented in the URL hash so the static UI can remain server-independent:

- `#/overview`
- `#/stats`
- `#/workouts`
- `#/import`
- `#/settings/profile`
- `#/settings/connection`

Selecting a view or Settings section adds a browser-history entry. Back and forward restore the corresponding view and active Settings section. On initial load, HEX reads the URL and preserves it rather than forcing Overview. Unknown or empty routes fall back to Overview and are canonicalized.

The one-time plaintext token is cleared from the visible UI when leaving the HealthExport connection section or Settings view. Returning to the section refreshes token status but cannot recover the old secret.


## Application updates

The Application/Updates section is separate from profile and HealthExport connection settings.

- Checking for updates is explicit and read-only; it shows installed version, latest stable version, release date, official release link, and release notes.
- Installing requires a separate confirmation and invokes only the fixed latest-release update request.
- Progress, success, and failure are visible in the UI. A successful update offers a reload action; failure points to the service journal and installer recovery behavior.
- Release notes are rendered as text, never as trusted HTML.
- The update API does not accept a version, URL, command, or arbitrary payload from the browser.
