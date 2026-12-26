package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shejby/hex/internal/storage"
)

type fakeReader struct{}

func (fakeReader) ListImports(context.Context, int, int) ([]storage.ImportRecord, storage.Page, error) {
	return []storage.ImportRecord{{ID: 1, SHA256: strings.Repeat("c", 64), WorkoutCount: 1}}, storage.Page{Limit: 50, Total: 1}, nil
}

func (fakeReader) ListWorkouts(_ context.Context, limit, offset int, _, _ string) ([]storage.WorkoutSummary, storage.Page, error) {
	return []storage.WorkoutSummary{{ID: 2, SourceID: "synthetic-read-001", Type: "running", StartDate: "2001-02-03T03:00:00Z"}}, storage.Page{Limit: limit, Offset: offset, Total: 1}, nil
}

func (fakeReader) WriteWorkoutsCSV(_ context.Context, dst io.Writer, _, _ string) (int64, error) {
	_, err := io.WriteString(dst, "source_name,source_workout_id,activity_type,display_name,start_date,end_date,distance,distance_unit,duration_seconds,energy,energy_unit\n")
	return 0, err
}

func (fakeReader) GetWorkout(_ context.Context, id int64) (storage.WorkoutDetail, error) {
	if id != 2 {
		return storage.WorkoutDetail{}, storage.ErrNotFound
	}
	return storage.WorkoutDetail{WorkoutSummary: storage.WorkoutSummary{ID: 2, SourceID: "synthetic-read-001"}, FirstImportID: 1}, nil
}

type combinedFake struct {
	*fakeImporter
	fakeReader
}

func TestReadAPIEndpoints(t *testing.T) {
	handler := New(combinedFake{fakeImporter: &fakeImporter{}})
	cases := []struct {
		path string
		want int
	}{
		{"/api/imports", http.StatusOK},
		{"/api/workouts?limit=10&offset=0&from=2001-02-01T00:00:00Z", http.StatusOK},
		{"/api/workouts/2", http.StatusOK},
		{"/api/workouts/999", http.StatusNotFound},
		{"/api/workouts/nope", http.StatusBadRequest},
		{"/api/workouts?limit=101", http.StatusBadRequest},
		{"/api/workouts?offset=-1", http.StatusBadRequest},
		{"/api/workouts?offset=1000001", http.StatusBadRequest},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s status=%d body=%s want=%d", tc.path, rec.Code, rec.Body.String(), tc.want)
		}
		if tc.want == http.StatusOK {
			var body map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Errorf("%s invalid JSON: %v", tc.path, err)
			}
		}
	}
}

func TestWorkoutCSVExport(t *testing.T) {
	handler := New(combinedFake{fakeImporter: &fakeImporter{}})
	req := httptest.NewRequest(http.MethodGet, "/api/workouts/export.csv?from=2001-02-01T00:00:00Z", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Fatalf("content type=%q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="hex-workouts.csv"` {
		t.Fatalf("content disposition=%q", got)
	}
	if !strings.Contains(rec.Body.String(), "source_workout_id") {
		t.Fatalf("CSV header missing: %q", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/workouts/export.csv?from=not-a-date", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid filter status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestReadAPIUnavailableWithoutReader(t *testing.T) {
	for _, path := range []string{"/api/imports", "/api/workouts", "/api/workouts/1"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		New(nil).ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s status=%d", path, rec.Code)
		}
	}
}
