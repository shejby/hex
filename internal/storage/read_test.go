package storage

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"path/filepath"
	"testing"

	"github.com/shejby/hex/internal/healthimport"
)

func TestReadImportsAndWorkouts(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "hex.db"), filepath.Join(root, "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	distance, duration := 5000.0, 1800.0
	raw := []byte(`{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},"metrics":[],"workouts":[{"id":"synthetic-read-001","type":"running","start_date":"2001-02-03T03:00:00Z","end_date":"2001-02-03T03:30:00Z","distance":5000,"distance_unit":"m","duration":1800,"metrics":[],"route":[]}]}`)
	doc := healthimport.Document{
		ExportDate: "2001-02-03T04:05:06Z",
		DateRange:  healthimport.DateRange{Start: "2001-02-01T00:00:00Z", End: "2001-02-04T00:00:00Z"},
		Workouts: []healthimport.Workout{{
			ID: "synthetic-read-001", Type: "running", StartDate: "2001-02-03T03:00:00Z", EndDate: "2001-02-03T03:30:00Z",
			Distance: &distance, DistanceUnit: "m", Duration: &duration, Metrics: []byte("[]"), Route: []byte("[]"),
		}},
		Raw: raw,
	}
	if _, err := store.Import(context.Background(), doc); err != nil {
		t.Fatal(err)
	}

	imports, importPage, err := store.ListImports(context.Background(), 10, 0)
	if err != nil || importPage.Total != 1 || len(imports) != 1 || imports[0].WorkoutCount != 1 {
		t.Fatalf("imports=%+v page=%+v err=%v", imports, importPage, err)
	}
	workouts, workoutPage, err := store.ListWorkouts(context.Background(), 10, 0, "2001-02-03T00:00:00Z", "2001-02-03T23:59:59Z")
	if err != nil || workoutPage.Total != 1 || len(workouts) != 1 || workouts[0].Distance == nil || *workouts[0].Distance != 5000 {
		t.Fatalf("workouts=%+v page=%+v err=%v", workouts, workoutPage, err)
	}
	detail, err := store.GetWorkout(context.Background(), workouts[0].ID)
	if err != nil || detail.FirstImportID != imports[0].ID || string(detail.Workout.Route) != "[]" {
		t.Fatalf("detail=%+v err=%v", detail, err)
	}
	var exported bytes.Buffer
	count, err := store.WriteWorkoutsCSV(context.Background(), &exported, "", "")
	if err != nil || count != 1 {
		t.Fatalf("CSV export count=%d err=%v", count, err)
	}
	csvRows, err := csv.NewReader(&exported).ReadAll()
	if err != nil || len(csvRows) != 2 {
		t.Fatalf("CSV rows=%v err=%v", csvRows, err)
	}
	if got := csvRows[0]; len(got) != 11 || got[0] != "source_name" || got[8] != "duration_seconds" {
		t.Fatalf("unexpected CSV header: %v", got)
	}
	if got := csvRows[1]; got[1] != "synthetic-read-001" || got[4] != "2001-02-03T03:00:00Z" || got[6] != "5000" || got[7] != "m" || got[8] != "1800" {
		t.Fatalf("unexpected CSV workout row: %v", got)
	}
	var filtered bytes.Buffer
	filteredCount, err := store.WriteWorkoutsCSV(context.Background(), &filtered, "2001-02-04T00:00:00Z", "")
	if err != nil || filteredCount != 0 {
		t.Fatalf("filtered CSV count=%d err=%v", filteredCount, err)
	}
	if _, err := store.GetWorkout(context.Background(), 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing error=%v", err)
	}
	if _, _, err := store.ListWorkouts(context.Background(), 10, 0, "2001-02-04T00:00:00Z", "2001-02-03T00:00:00Z"); !errors.Is(err, ErrInvalidFilter) {
		t.Fatalf("invalid date bounds error=%v", err)
	}
}

func TestRunningEffortsCacheRebuildsWhenAlgorithmVersionChanges(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "hex.db"), filepath.Join(root, "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// A row created before algorithm versioning receives the migration default (1).
	if _, err := store.db.ExecContext(context.Background(), `INSERT INTO running_efforts_cache(id, payload_json, updated_at) VALUES(1, '[]', 'old')`); err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.GetRunningEffortsCache(context.Background()); err != nil || found {
		t.Fatalf("legacy cache found=%v err=%v, want cache miss", found, err)
	}

	if err := store.SetRunningEffortsCache(context.Background(), []byte(`[{"label":"Half marathon"}]`)); err != nil {
		t.Fatal(err)
	}
	payload, found, err := store.GetRunningEffortsCache(context.Background())
	if err != nil || !found || string(payload) != `[{"label":"Half marathon"}]` {
		t.Fatalf("versioned cache payload=%s found=%v err=%v", payload, found, err)
	}
}
