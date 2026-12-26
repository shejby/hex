package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shejby/hex/internal/healthimport"
)

func TestImportReaderStreamsArchiveAndDeduplicates(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "data", "hex.db"), filepath.Join(root, "data", "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	raw := `{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-03T23:59:59Z"},"metrics":[{"large":"metric"}],"workouts":[{"id":"stream-run-001","type":"running","start_date":"2001-02-02T08:00:00Z","end_date":"2001-02-02T08:30:00Z","route":[{"lat":1,"lon":2}]}]}`
	first, err := store.ImportReader(context.Background(), 1, strings.NewReader(raw), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if first.Duplicate || first.WorkoutCount != 1 || first.ID == 0 {
		t.Fatalf("unexpected first import: %+v", first)
	}
	second, err := store.ImportReader(context.Background(), 1, strings.NewReader(raw), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Duplicate || second.ID != first.ID || second.WorkoutCount != 1 {
		t.Fatalf("unexpected duplicate result: %+v", second)
	}
	archive := filepath.Join(root, "data", "imports", first.SHA256[:2], first.SHA256+".json")
	got, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != raw {
		t.Fatal("streamed archive differs from original bytes")
	}
}

func TestImportReaderEnforcesSizeLimitBeforeParsing(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "hex.db"), filepath.Join(root, "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_, err = store.ImportReader(context.Background(), 1, strings.NewReader(strings.Repeat("x", 33)), 32)
	if !errors.Is(err, healthimport.ErrTooLarge) {
		t.Fatalf("error=%v, want ErrTooLarge", err)
	}
}
