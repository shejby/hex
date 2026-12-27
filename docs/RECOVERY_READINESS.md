# Sleep and training readiness

HEX keeps two concepts separate:

- **Sleep score (0–100):** sleep duration relative to the person's own baseline.
- **Training readiness (0–100):** a weighted, baseline-relative view of sleep, HRV, resting heart rate, and recent training load.

## Inputs

The first scoring package accepts sleep duration, a personal sleep baseline, one consistently selected HRV metric and its baseline, resting heart rate and its baseline, and a 7-day-to-28-day training-load ratio. Baselines must be derived from the user's own history; population averages are not substituted.

HRV must remain consistent by metric and source (for example, do not mix SDNN and RMSSD). The adapter that reads HealthExport data must preserve the metric identity and units.

## Recommendations

The output vocabulary is **SKIP**, **EASY**, **HARD**, and **LONG**. Missing inputs reduce confidence. HEX will only recommend HARD or LONG when all four signal groups are available. An empty or immature history defaults to EASY, not a fabricated score. The result includes the available/missing signals and explanatory reasons.

The initial thresholds are explicit and conservative heuristics, not a validated physiological model. They should be calibrated against real imported data and user feedback before being treated as prescriptive. SKIP is a training suggestion, not a health diagnosis.

## Follow-up integration

The scoring package is independent of the HealthExport adapter. The next integration step must inspect real metrics, category_metrics, and sleep_summaries payload shapes, ingest them transactionally, build rolling personal baselines, and expose the result in the daily overview. Sleep stages and interruptions should be added only when their semantics are confirmed by the source data; they must not be guessed from opaque records.
