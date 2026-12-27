# Sleep and training readiness

HEX keeps two concepts separate:

- **Sleep score (0–100):** total sleep duration relative to the person's own baseline.
- **Training readiness (0–100):** a weighted, baseline-relative view of sleep, HRV, resting heart rate, and recent running load.

## HealthExport integration

The full-export streaming importer now reads:

- `sleep_summaries`: session start/end, total sleep, awake, core, deep, REM, and unspecified-asleep durations. Per-sample sleep heart-rate data and source/device identifiers are not retained.
- `metrics` → `Heart Rate Variability`: daily values in milliseconds.
- `metrics` → `Resting Heart Rate`: daily values in beats per minute.

Other top-level metric groups and category metrics continue to be skipped by the streaming parser. Original export archives remain unchanged. Sleep sessions and the two selected recovery metrics are written transactionally alongside workout indexing, and repeated imports update matching records rather than duplicating them. On upgrade, HEX backfills these tables from previously archived imports; the original exports are not modified.

## Baselines and recommendation

Baselines use the user's own history; population averages are not substituted. HEX currently requires at least seven prior daily observations within the preceding 28 days to establish a sleep, HRV, or resting-heart-rate baseline. Training load compares the latest seven days of running distance with the preceding 28-day average week.

The output vocabulary is **SKIP**, **EASY**, **HARD**, and **LONG**. Missing inputs reduce confidence. HEX only recommends HARD or LONG when all four signal groups are available. An empty or immature history defaults to EASY, not a fabricated score. The result includes available/missing signals and explanatory reasons.

HRV is identified by the HealthExport metric label and unit. If exports from different devices or algorithms are mixed under that same label, HEX may not be able to distinguish them from this aggregate schema; this is a limitation of the current first pass and should be revisited before treating HRV comparisons as definitive.

## Safety and calibration

The initial thresholds are transparent, conservative heuristics, not a validated physiological model. They should be calibrated against real imported data and user feedback before being treated as prescriptive. SKIP is a training suggestion, not a health diagnosis. The overview should be read alongside how the runner feels, pain, illness, and other context.
