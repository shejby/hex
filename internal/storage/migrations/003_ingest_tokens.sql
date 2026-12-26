CREATE TABLE IF NOT EXISTS ingest_tokens (
    id INTEGER PRIMARY KEY,
    profile_id INTEGER NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    revoked_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_ingest_tokens_profile_active
    ON ingest_tokens(profile_id, revoked_at);
