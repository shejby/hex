ALTER TABLE profiles ADD COLUMN annual_milestone_km REAL NOT NULL DEFAULT 100 CHECK (annual_milestone_km >= 0);
