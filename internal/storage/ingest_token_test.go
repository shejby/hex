package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"
)

func TestIngestTokenRotationAndRevocation(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "hex.db"), filepath.Join(root, "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	first, err := store.CreateIngestToken(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 64 {
		t.Fatalf("token length = %d, want 64", len(first))
	}
	digest := sha256.Sum256([]byte(first))
	var stored string
	if err := store.db.QueryRowContext(ctx, "SELECT token_hash FROM ingest_tokens WHERE revoked_at IS NULL").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != hex.EncodeToString(digest[:]) || stored == first {
		t.Fatal("database must contain only the token digest")
	}
	profileID, err := store.ResolveIngestToken(ctx, first)
	if err != nil || profileID != 1 {
		t.Fatalf("resolve token: profile=%d err=%v", profileID, err)
	}
	second, err := store.CreateIngestToken(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if second == first {
		t.Fatal("rotation must generate a new token")
	}
	if _, err := store.ResolveIngestToken(ctx, first); err != ErrNotFound {
		t.Fatalf("old token error = %v, want ErrNotFound", err)
	}
	if _, err := store.ResolveIngestToken(ctx, second); err != nil {
		t.Fatalf("new token should resolve: %v", err)
	}
	if err := store.RevokeIngestToken(ctx, 1); err != nil {
		t.Fatal(err)
	}
	configured, err := store.HasIngestToken(ctx, 1)
	if err != nil || configured {
		t.Fatalf("configured=%t err=%v, want false", configured, err)
	}
	if _, err := store.ResolveIngestToken(ctx, second); err != ErrNotFound {
		t.Fatalf("revoked token error = %v, want ErrNotFound", err)
	}
}
