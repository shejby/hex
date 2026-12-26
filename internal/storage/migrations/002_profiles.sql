CREATE TABLE IF NOT EXISTS profiles (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL DEFAULT '',
    activity_focus TEXT NOT NULL DEFAULT 'running',
    distance_unit TEXT NOT NULL DEFAULT 'km',
    timezone TEXT NOT NULL DEFAULT 'Europe/Prague',
    weekly_run_goal INTEGER NOT NULL DEFAULT 3 CHECK (weekly_run_goal BETWEEN 1 AND 14),
    weekly_distance_goal_km REAL NOT NULL DEFAULT 18 CHECK (weekly_distance_goal_km >= 0),
    annual_distance_goal_km REAL NOT NULL DEFAULT 1000 CHECK (annual_distance_goal_km >= 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
INSERT OR IGNORE INTO profiles(id, name, created_at, updated_at)
VALUES(1, '', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
ALTER TABLE imports ADD COLUMN profile_id INTEGER NOT NULL DEFAULT 1;
ALTER TABLE workouts ADD COLUMN profile_id INTEGER NOT NULL DEFAULT 1;
CREATE INDEX IF NOT EXISTS idx_imports_profile_imported ON imports(profile_id, imported_at DESC);
CREATE INDEX IF NOT EXISTS idx_workouts_profile_start ON workouts(profile_id, start_date DESC);
