ALTER TABLE profiles ADD COLUMN onboarding_complete INTEGER NOT NULL DEFAULT 0;
UPDATE profiles SET onboarding_complete=1 WHERE name <> '';
