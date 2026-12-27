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

func TestImportReaderPersistsSleepAndRecoveryMetrics(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "hex.db"), filepath.Join(root, "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	raw := `{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},"metrics":[{"display_name":"Heart Rate Variability","unit":"ms","data_points":[{"timestamp":"2001-02-02T00:00:00Z","value":42,"unit":"ms"}]},{"display_name":"Resting Heart Rate","unit":"bpm","data_points":[{"timestamp":"2001-02-02T00:00:00Z","value":55,"unit":"bpm"}]}],"sleep_summaries":[{"session_start":"2001-02-02T22:00:00Z","session_end":"2001-02-03T06:00:00Z","total_sleep_seconds":27000,"awake_seconds":1800,"core_seconds":15000,"deep_seconds":6000,"rem_seconds":6000,"asleep_unspecified_seconds":0,"heart_rate_samples":[{"value":55,"unit":"bpm"}]}],"workouts":[]}`
	if _, err := store.ImportReader(context.Background(), 1, strings.NewReader(raw), 1<<20); err != nil {
		t.Fatal(err)
	}
	data, err := store.GetRecoveryData(context.Background(), 1, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Sleep) != 1 || data.Sleep[0].TotalSleepSeconds != 27000 {
		t.Fatalf("unexpected sleep records: %+v", data.Sleep)
	}
	if len(data.Metrics) != 2 {
		t.Fatalf("got %d recovery metrics, want 2: %+v", len(data.Metrics), data.Metrics)
	}
}

func TestRecoveryBackfillReprocessesExistingImportArchive(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "hex.db"), filepath.Join(root, "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	raw := `{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},"metrics":[{"display_name":"Heart Rate Variability","unit":"ms","data_points":[{"timestamp":"2001-02-02T00:00:00Z","value":42,"unit":"ms"}]}],"sleep_summaries":[{"session_start":"2001-02-02T22:00:00Z","session_end":"2001-02-03T06:00:00Z","total_sleep_seconds":27000,"awake_seconds":1800,"core_seconds":15000,"deep_seconds":6000,"rem_seconds":6000,"asleep_unspecified_seconds":0}],"workouts":[]}`
	if _, err := store.ImportReader(context.Background(), 1, strings.NewReader(raw), 1<<20); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("DELETE FROM recovery_imports"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("DELETE FROM sleep_sessions"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("DELETE FROM recovery_metrics"); err != nil {
		t.Fatal(err)
	}
	if err := store.backfillRecoveryData(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, err := store.GetRecoveryData(context.Background(), 1, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Sleep) != 1 || len(data.Metrics) != 1 {
		t.Fatalf("backfill did not restore recovery data: %+v", data)
	}
}
