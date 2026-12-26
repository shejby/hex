CREATE INDEX IF NOT EXISTS idx_workouts_julianday_start_date ON workouts(julianday(start_date));
