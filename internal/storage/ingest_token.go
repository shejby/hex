package storage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// CreateIngestToken revokes any previous token for the profile and returns a
// new high-entropy bearer token. Only its SHA-256 digest is persisted.
func (s *Store) CreateIngestToken(ctx context.Context, profileID int64) (string, error) {
	if profileID < 1 {
		return "", errors.New("profile ID must be positive")
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate ingest token: %w", err)
	}
	token := hex.EncodeToString(random)
	digest := sha256.Sum256([]byte(token))
	now := time.Now().UTC().Format(time.RFC3339Nano)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin ingest token rotation: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, "UPDATE ingest_tokens SET revoked_at=? WHERE profile_id=? AND revoked_at IS NULL", now, profileID); err != nil {
		return "", fmt.Errorf("revoke previous ingest token: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO ingest_tokens(profile_id, token_hash, created_at) VALUES(?, ?, ?)", profileID, hex.EncodeToString(digest[:]), now); err != nil {
		return "", fmt.Errorf("store ingest token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit ingest token rotation: %w", err)
	}
	return token, nil
}

// HasIngestToken reports whether a profile currently has an active token.
func (s *Store) HasIngestToken(ctx context.Context, profileID int64) (bool, error) {
	var exists bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM ingest_tokens WHERE profile_id=? AND revoked_at IS NULL)", profileID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check ingest token: %w", err)
	}
	return exists, nil
}

// RevokeIngestToken immediately invalidates all active ingest tokens for a profile.
func (s *Store) RevokeIngestToken(ctx context.Context, profileID int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE ingest_tokens SET revoked_at=? WHERE profile_id=? AND revoked_at IS NULL", time.Now().UTC().Format(time.RFC3339Nano), profileID)
	if err != nil {
		return fmt.Errorf("revoke ingest token: %w", err)
	}
	return nil
}

// ResolveIngestToken returns the profile bound to an active bearer token.
func (s *Store) ResolveIngestToken(ctx context.Context, token string) (int64, error) {
	digest := sha256.Sum256([]byte(token))
	var profileID int64
	err := s.db.QueryRowContext(ctx, "SELECT profile_id FROM ingest_tokens WHERE token_hash=? AND revoked_at IS NULL", hex.EncodeToString(digest[:])).Scan(&profileID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("resolve ingest token: %w", err)
	}
	return profileID, nil
}
