# Health data expansion: storage model proposal

**Status:** proposal only. This document does not add tables, endpoints, or
support for new data types.

HEX currently treats the HealthExport full export as the source of truth,
preserves each accepted document, and normalizes workouts for querying. The
next data-model step should make non-workout health data queryable without
turning the database into a copy of every vendor-specific JSON structure.

## Goals

- Preserve the original source document byte-for-byte for audit and future
  reprocessing.
- Retain source identity, provenance, units, and time bounds for normalized
  records.
- Support time-series measurements and interval/session records.
- Keep the running experience fast and understandable.
- Allow new HealthExport fields and future sources without destructive schema
  rewrites.
- Keep the first deployment single-owner and local-first.

## Proposed record families

| Family | Purpose | Examples |
|---|---|---|
| Source imports | Immutable record of each accepted document | digest, source, import time, export range |
| Metric definitions | Describes a measurement and its unit | resting heart rate, steps, body mass |
| Metric samples | Timestamped scalar observations | heart rate sample, step count, weight |
| Category records | Discrete labelled events or states | mindful session, medication event, symptom category |
| Sessions | Bounded activities with a start and end | sleep session, workout |
| Session samples | Measurements associated with a session | workout heart rate, sleep heart rate |
| Provenance | Origin of a value | app/source name, device, bundle identifier |

These are conceptual families, not a requirement to create one table per row.
Before implementation, inspect the exact fields and cardinality of each
supported HealthExport section and choose the smallest relational schema that
preserves the distinctions.

## Identity and deduplication

- Keep the source document SHA-256 digest as the import-level identity.
- Prefer stable source record identifiers when the export provides them.
- Do not use a rounded measurement value or timestamp alone as a global key.
- Where a source provides no stable identifier, define a documented
  source-scoped composite identity and test collisions with synthetic data.
- Re-importing an identical document must remain idempotent.
- Overlapping exports must not erase the original import history.

Profile scoping must remain explicit in normalized records. The current product
is single-owner; this is a forward-compatible storage boundary, not a claim
that multi-profile authorization exists.

## Units, time, and provenance

- Store the source value and source unit without silent conversion.
- Preserve source timestamps and offsets where supplied; normalize instants to
  UTC for ordering and range queries.
- Keep provenance attached to each measurement or record, not only to the
  import as a whole.
- Treat missing, empty, and zero values as distinct states.
- Derived values must identify their formula, input records, and unit. Do not
  overwrite source-reported values with derived values.

## Query and API direction

Expose domain-oriented read APIs rather than returning a generic dump of every
table. Candidate read surfaces:

- daily and weekly metric summaries for selected metric families;
- sleep-session list and detail;
- time-series samples for a bounded date range;
- source and provenance metadata for each returned value.

Every list endpoint should use bounded pagination and date ranges. Large sample
series should not be embedded in overview responses. Running summaries should
continue to be derived from workout records, not from an unrelated generic
metric aggregate.

## Privacy and operational constraints

- Never log raw samples, identifiers, health measurements, or GPS coordinates.
- Do not put real exports or values derived from them in fixtures, screenshots,
  documentation, or CI artifacts.
- Public tests must use independently fabricated synthetic records.
- Keep source archives, database files, and backups outside the repository.
- Review retention and deletion semantics before adding user-facing deletion.

## Decisions still required before implementation

1. Which non-workout sections should be queryable first (sleep, daily metrics,
   or category records)?
2. Does HealthExport provide stable identifiers for each family across full
   and incremental exports?
3. How should corrected or deleted source records be represented?
4. Which metric families deserve first-class UI summaries versus an
   export-only/raw-data view?

The recommended next implementation should answer these questions for one
data family at a time, with a migration, synthetic fixtures, API contract,
tests, and privacy review in the same change.
