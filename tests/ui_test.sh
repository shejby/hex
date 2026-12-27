#!/usr/bin/env bash
set -euo pipefail

node --check ui/assets/app.js

grep -Fq '[hidden] { display: none !important; }' ui/assets/app.css

grep -Fq 'id="workout-filters"' ui/index.html
grep -Fq 'id="imports-table-wrap"' ui/index.html
grep -Fq '"/api/workouts?"' ui/assets/app.js
grep -Fq '"/api/imports?"' ui/assets/app.js
grep -Fq 'method: "POST"' ui/assets/app.js
grep -Fq 'textContent' ui/assets/app.js


grep -Fq 'id="workout-detail-section"' ui/index.html
grep -Fq '"/api/workouts/"' ui/assets/app.js
grep -Fq 'renderWorkoutMap(route)' ui/assets/app.js
grep -Fq 'L.polyline(latLngs' ui/assets/app.js
grep -Fq 'bindTooltip("Start")' ui/assets/app.js
grep -Fq 'bindTooltip("Finish")' ui/assets/app.js
grep -Fq 'data-view-target="workouts">Activity log' ui/index.html
grep -Fq 'openstreetmap.org' ui/assets/app.js

grep -Fq 'id="running-dashboard-content"' ui/index.html
grep -Fq '"/api/running/summary"' ui/assets/app.js
grep -Fq 'Weeks with at least 2 runs' ui/index.html
grep -Fq '4-week average' ui/index.html

grep -Fq 'window.location.hash.replace' ui/assets/app.js
grep -Fq 'window.addEventListener("popstate", applyRoute)' ui/assets/app.js
grep -Fq '"#/settings/"' ui/assets/app.js
grep -Fq 'data-settings-target="connection"' ui/index.html
grep -Fq 'selection.addRange(range)' ui/assets/app.js

grep -Fq 'data-settings-target="updates"' ui/index.html
grep -Fq 'id="apply-update"' ui/index.html
grep -Fq 'id="update-release-notes"' ui/index.html
grep -Fq 'fetch("/api/updates", { method: "POST", cache: "no-store" })' ui/assets/app.js
grep -Fq 'window.setTimeout(() => pollUpdateStatus' ui/assets/app.js
grep -Fq 'target="_blank" rel="noopener noreferrer"' ui/index.html

echo "UI checks passed."
