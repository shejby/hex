# HealthExport JSON contract

This document records the structure observed in the HealthExport JSON export used during development. It describes field names and types only; it deliberately contains no personal measurements, timestamps, identifiers, device names, or route coordinates.

The format is treated as version-tolerant input, not as a schema HEX owns. HealthExport may add fields or change which optional sections are populated.

## Document envelope

The observed full-export envelope contains:

| Field | Type | Notes |
|---|---|---|
| `export_date` | RFC 3339 timestamp string | Export creation time |
| `date_range` | object | Contains `start`, `end` timestamp strings and optional `days` integer |
| `metrics` | array | Metric definitions and data points |
| `category_metrics` | array | Category-oriented records |
| `sleep_summaries` | array | Sleep sessions and optional associated samples |
| `workouts` | array | Workout records |
| `metadata` | object | Export format, app/OS/device metadata, aggregation level |

An incremental/simplified export variant was also observed. It uses a different `metrics` object keyed by metric family (including activity calories, blood pressure, heart rate, sleep, steps, weight, and workouts) and includes `sync_type` (for example, initial or incremental). Its workout summaries are not shaped like the detailed workout objects in the full export. HEX must detect and report this variant explicitly rather than silently treating it as the full-export format.

## Full-export metric records

Each item in `metrics` has `id`, `display_name`, `category`, `aggregation_level`, `data_points`, and usually `unit`.

A metric data point contains timestamp fields (`timestamp`, `start_date`, `end_date`), numeric `value`, `unit`, `provenance`, and a `source` object. The source object observed here contains a `name`.

Each `category_metrics` item has `id`, `display_name`, `category`, `aggregation_level`, and `data_points`. Category data points additionally include a stable-looking `id` and `label`; their source object may include `name`, `device`, and `bundle_identifier`.

## Sleep summaries

A sleep summary contains `session_start`, `session_end`, `total_sleep_seconds`, stage-duration fields (`awake_seconds`, `core_seconds`, `deep_seconds`, `rem_seconds`, and `asleep_unspecified_seconds`), `source`, and `heart_rate_samples`.

Sleep heart-rate samples use the same general sample shape as workout metric samples: timestamp fields, numeric `value`, `unit`, `provenance`, source metadata, and sometimes an `id`.

## Workouts

A detailed workout contains:

- Identity and classification: `id`, `type`, `display_name`.
- Time bounds: `start_date`, `end_date`.
- Summary totals: `distance`, `distance_unit`, `duration`, `energy`, `energy_unit`.
- `reported_totals` and `derived_totals` objects.
- `source` metadata.
- Optional or potentially empty `heart_rate` and `metrics` collections.
- `events` describing intervals such as pause/resume/segment.
- `route` containing timestamped location samples.

Workout metric descriptors contain `id`, `display_name`, `unit`, `provenance`, `average`, optional `maximum`, and `samples`. Samples contain `timestamp`, `start_date`, `end_date`, `value`, `unit`, `provenance`, optional `id`, and `source`.

Route points contain `timestamp`, `latitude`, `longitude`, `altitude`, `speed`, `course`, `horizontal_accuracy`, and `vertical_accuracy`.

## Import compatibility policy

1. Require a valid JSON object, `export_date`, and a valid `date_range.start` / `date_range.end`.
2. Recognize full exports and simplified sync exports as distinct formats. The first parser implementation accepts only the detailed full-export format.
3. Preserve unknown fields in the original source document; do not reject an export solely because it contains additional fields.
4. Treat optional sections and empty arrays as valid.
5. Validate workout identity and time bounds before normalization. Do not assume every workout has a route or every metric has samples.
6. Keep source units and provenance. Do not silently convert units or derive values in the import layer.
7. Preserve the original source bytes separately from normalized records once persistence is implemented.
8. Never log raw documents, sample values, identifiers, or location data.

## Known uncertainty

This is an observed structure, not a formal vendor specification. The exact optionality of fields across HealthExport versions and export modes is not yet established. The simplified sync format needs its own parser and tests before it is accepted by HEX.
