# Activity maps

The Activity log presents individual GPS tracks in workout details. The route is read from the already-preserved workout payload; no coordinates are copied into a separate table or sent to a HEX backend endpoint.

## Map rendering

- Leaflet is loaded on demand only when an activity contains a route.
- The route is drawn as a line, with distinct start and finish markers.
- The map fits the available route bounds and disables scroll-wheel zoom by default.
- Activities without GPS data continue to work normally.
- The Activity Log includes an optional running heatmap view. It fetches running GPS routes from the existing workout-detail API, aggregates nearby samples in the browser, and renders weighted density markers over Leaflet. Date presets include all time, the last 12 months, this year, and a custom range.
- GPS samples remain in the private SQLite workout payloads and are not sent to an external heatmap provider. The browser loads route details in small batches and samples long tracks to bound rendering work.

## Privacy

HEX keeps the original GPS route in its private SQLite database and renders it in the browser. Base map tiles are requested from the public OpenStreetMap tile service over HTTPS. Those requests disclose the viewer's IP address and the geographic tile areas being viewed to that service. The route coordinates themselves are not submitted as tile-provider query parameters, but the displayed map area can reveal an approximate location. A future configuration option may allow a self-hosted or alternative tile provider.

OpenStreetMap tile usage is subject to its [tile usage policy](https://operations.osmfoundation.org/policies/tiles/) and map data attribution requirements. The UI displays attribution and a privacy note alongside each map.
