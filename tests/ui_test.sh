#!/usr/bin/env bash
set -euo pipefail

node --check ui/assets/app.js

grep -Fq 'id="workout-filters"' ui/index.html
grep -Fq 'id="imports-table-wrap"' ui/index.html
grep -Fq '"/api/workouts?"' ui/assets/app.js
grep -Fq '"/api/imports?"' ui/assets/app.js
grep -Fq 'method: "POST"' ui/assets/app.js
grep -Fq 'textContent' ui/assets/app.js

echo "UI checks passed."
