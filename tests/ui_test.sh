#!/usr/bin/env bash
set -euo pipefail

node --check ui/assets/app.js

python3 - <<'PY'
from html.parser import HTMLParser
from pathlib import Path

VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input",
        "link", "meta", "param", "source", "track", "wbr"}

class StructureCheck(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.stack = []
        self.ids = {}
        self.overview_descendants = set()

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        element_id = attrs.get("id")
        if element_id:
            assert element_id not in self.ids, f"duplicate id: {element_id}"
            self.ids[element_id] = (tag, tuple(self.stack))
        if any(parent == ("section", "overview") for parent in self.stack):
            if element_id:
                self.overview_descendants.add(element_id)
        if tag not in VOID:
            self.stack.append((tag, attrs.get("data-app-view")))

    def handle_startendtag(self, tag, attrs):
        self.handle_starttag(tag, attrs)
        if tag not in VOID:
            self.handle_endtag(tag)

    def handle_endtag(self, tag):
        assert self.stack and self.stack[-1][0] == tag, (
            f"misnested </{tag}>; open elements: {self.stack[-8:]}"
        )
        self.stack.pop()

parser = StructureCheck()
parser.feed(Path("ui/index.html").read_text())
parser.close()
assert not parser.stack, f"unclosed elements: {parser.stack[-8:]}"
for element_id in ("running-dashboard-content", "recovery-content", "recovery-recommendation",
                   "running-distance", "running-chart"):
    assert element_id in parser.ids, f"missing overview element: {element_id}"
assert "recovery-recommendation" in parser.overview_descendants, (
    "recovery cards must remain inside the overview view"
)
assert "running-distance" in parser.overview_descendants, (
    "running metrics must remain inside the overview view"
)
PY

grep -Fq '[hidden] { display: none !important; }' ui/assets/app.css

! grep -Fq 'id="workout-filters"' ui/index.html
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
grep -Fq 'id="app-version" href="#/settings/updates"' ui/index.html
grep -Fq 'id="update-confirmation"' ui/index.html
grep -Fq 'id="confirm-update"' ui/index.html
grep -Fq 'id="cancel-update"' ui/index.html
grep -Fq 'let updateCheckStarted = false' ui/assets/app.js
grep -Fq 'checkForUpdates();' ui/assets/app.js
! grep -Fq 'window.confirm("Install "' ui/assets/app.js
grep -Fq 'id="profile-message" class="profile-save-state privacy-note" role="status" aria-live="polite" hidden' ui/index.html
grep -Fq '.settings-nav button.active' ui/assets/app.css

echo "UI checks passed."
