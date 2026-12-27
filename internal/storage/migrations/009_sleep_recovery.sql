CREATE TABLE sleep_sessions (
 id INTEGER PRIMARY KEY,
 profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
 session_start TEXT NOT NULL, session_end TEXT NOT NULL,
 total_sleep_seconds REAL NOT NULL DEFAULT 0, awake_seconds REAL NOT NULL DEFAULT 0,
 core_seconds REAL NOT NULL DEFAULT 0, deep_seconds REAL NOT NULL DEFAULT 0,
 rem_seconds REAL NOT NULL DEFAULT 0, asleep_unspecified_seconds REAL NOT NULL DEFAULT 0,
 UNIQUE(profile_id,session_start,session_end)
);
CREATE INDEX sleep_sessions_start_idx ON sleep_sessions(profile_id,session_start);
CREATE TABLE recovery_metrics (
 id INTEGER PRIMARY KEY,
 profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
 metric_name TEXT NOT NULL CHECK(metric_name IN ('Heart Rate Variability','Resting Heart Rate')),
 timestamp TEXT NOT NULL, value REAL NOT NULL, unit TEXT NOT NULL,
 UNIQUE(profile_id,metric_name,timestamp,unit)
);
CREATE INDEX recovery_metrics_time_idx ON recovery_metrics(profile_id,metric_name,timestamp);

CREATE TABLE recovery_imports (
    import_id INTEGER PRIMARY KEY REFERENCES imports(id) ON DELETE CASCADE,
    processed_at TEXT NOT NULL
);
