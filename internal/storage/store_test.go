package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/shejby/hex/internal/healthimport"
)

func TestImportPreservesSourceAndDeduplicates(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "data", "hex.db"), filepath.Join(root, "data", "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	raw := []byte(`{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-03T23:59:59Z"},"metrics":[],"workouts":[{"id":"synthetic-workout-001","type":"running","start_date":"2001-02-02T08:00:00Z","end_date":"2001-02-02T08:30:00Z"}]}`)
	doc := healthimport.Document{
		ExportDate: "2001-02-03T04:05:06Z",
		DateRange: healthimport.DateRange{
			Start: "2001-02-01T00:00:00Z",
			End:   "2001-02-03T23:59:59Z",
		},
		Workouts: []healthimport.Workout{{
			ID:        "synthetic-workout-001",
			Type:      "running",
			StartDate: "2001-02-02T08:00:00Z",
			EndDate:   "2001-02-02T08:30:00Z",
		}},
		Raw: raw,
	}

	first, err := store.Import(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if first.Duplicate || first.ID == 0 || first.WorkoutCount != 1 {
		t.Fatalf("unexpected first import: %+v", first)
	}
	second, err := store.Import(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Duplicate || second.ID != first.ID {
		t.Fatalf("expected duplicate result: %+v", second)
	}

	for _, directory := range []string{filepath.Join(root, "data"), filepath.Join(root, "data", "imports")} {
		info, err := os.Stat(directory)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0700 {
			t.Fatalf("directory %s permissions = %o, want 700", directory, info.Mode().Perm())
		}
	}

	archive := filepath.Join(root, "data", "imports", first.SHA256[:2], first.SHA256+".json")
	got, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(raw) {
		t.Fatal("archived source differs from original bytes")
	}
	info, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("archive permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestOpenRejectsMissingPaths(t *testing.T) {
	if _, err := Open(context.Background(), "", ""); err == nil {
		t.Fatal("expected missing paths to be rejected")
	}
}

func TestOpenRequiresAbsolutePaths(t *testing.T) {
	if _, err := Open(context.Background(), "relative/hex.db", "relative/imports"); err == nil {
		t.Fatal("expected relative storage paths to be rejected")
	}
}

func TestOpenRejectsWorldAccessibleStorageDirectory(t *testing.T) {
	root := privateTempDir(t)
	dataDir := filepath.Join(root, "shared")
	if err := os.Mkdir(dataDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dataDir, 0755); err != nil {
		t.Fatal(err)
	}
	err := func() error {
		store, err := Open(context.Background(), filepath.Join(dataDir, "hex.db"), filepath.Join(dataDir, "imports"))
		if err != nil {
			return err
		}
		return store.Close()
	}()
	if err == nil {
		t.Fatal("expected world-accessible storage directory to be rejected")
	}
	info, statErr := os.Stat(dataDir)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if info.Mode().Perm() != 0755 {
		t.Fatalf("Open changed shared directory permissions to %o", info.Mode().Perm())
	}
}

func privateTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}
