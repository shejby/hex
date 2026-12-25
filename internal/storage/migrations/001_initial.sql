CREATE TABLE IF NOT EXISTS imports (
    id INTEGER PRIMARY KEY,
    sha256 TEXT NOT NULL UNIQUE,
    export_date TEXT NOT NULL,
    range_start TEXT NOT NULL,
    range_end TEXT NOT NULL,
    workout_count INTEGER NOT NULL DEFAULT 0,
    imported_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS workouts (
    id INTEGER PRIMARY KEY,
    source_name TEXT NOT NULL DEFAULT '',
    source_workout_id TEXT NOT NULL,
    workout_type TEXT NOT NULL,
    start_date TEXT NOT NULL,
    end_date TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    first_import_id INTEGER NOT NULL REFERENCES imports(id),
    UNIQUE(source_name, source_workout_id)
);
CREATE INDEX IF NOT EXISTS idx_workouts_start_date ON workouts(start_date);
CREATE INDEX IF NOT EXISTS idx_imports_imported_at ON imports(imported_at);
