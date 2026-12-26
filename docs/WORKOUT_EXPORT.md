# Workout CSV export

HEX provides a downloadable CSV summary of normalized workouts at:

`GET /api/workouts/export.csv`

The Workouts view exposes the same export through **Export CSV**. If date
filters are applied, the export includes every workout whose start timestamp
falls within the selected inclusive range. It is not limited to the currently
visible page. Rows are ordered chronologically, oldest first.

## CSV contract

The first row is a stable header:

| Column | Meaning |
|---|---|
| `source_name` | Source application or provider name |
| `source_workout_id` | Identifier supplied by the source |
| `activity_type` | Source activity type |
| `display_name` | Optional display name |
| `start_date` | RFC 3339 start timestamp, including offset when supplied |
| `end_date` | RFC 3339 end timestamp, including offset when supplied |
| `distance` | Source-reported distance; blank when absent |
| `distance_unit` | Unit paired with distance |
| `duration_seconds` | Source-reported duration in seconds; blank when absent |
| `energy` | Source-reported energy; blank when absent |
| `energy_unit` | Unit paired with energy |

Values and units are not silently converted. Missing numeric values are empty
cells, not zero. CSV uses standard RFC 4180 quoting and UTF-8 encoding.

To reduce spreadsheet formula-injection risk, text fields beginning with
`=`, `+`, `-`, or `@` (also after leading whitespace) are prefixed with an
apostrophe. This is a spreadsheet-safety transformation; remove that leading
apostrophe if the original literal text is required for machine processing.

## Privacy and scope

This export contains workout summary fields only. It deliberately excludes GPS
routes, coordinates, heart-rate samples, metric series, event streams, and
other detailed payload data. The original HealthExport documents remain the
authoritative preserved source. CSV is intended for analysis and interoperability,
not as a lossless replacement for those originals.

Date filters use the same RFC 3339 `from` and `to` query parameters as
`GET /api/workouts` and are evaluated against workout start timestamps.
