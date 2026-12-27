ALTER TABLE profiles ADD COLUMN long_run_goal_km REAL NOT NULL DEFAULT 12 CHECK (long_run_goal_km >= 0 AND long_run_goal_km <= 1000);
