package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shejby/hex/internal/healthimport"
	"github.com/shejby/hex/internal/storage"
)

const syntheticExport = `{
  "export_date": "2001-02-03T04:05:06Z",
  "date_range": {
    "start": "2001-02-01T00:00:00Z",
    "end": "2001-02-04T00:00:00Z"
  },
  "metrics": [],
  "workouts": [
    {
      "id": "synthetic-api-workout-001",
      "type": "running",
      "start_date": "2001-02-03T03:00:00Z",
      "end_date": "2001-02-03T03:30:00Z"
    }
  ]
}`

type fakeProfileStore struct {
	profile storage.Profile
	err     error
}

func (f *fakeProfileStore) GetProfile(context.Context) (storage.Profile, error) {
	return f.profile, f.err
}

func (f *fakeProfileStore) UpdateProfile(_ context.Context, p storage.Profile) (storage.Profile, error) {
	if f.err != nil {
		return storage.Profile{}, f.err
	}
	p.ID = 1
	return p, nil
}

type profileTestServer struct {
	*fakeImporter
	*fakeProfileStore
}

type fakeImporter struct {
	result storage.ImportResult
	err    error
	called bool
	doc    healthimport.Document
}

func (f *fakeImporter) Import(_ context.Context, doc healthimport.Document) (storage.ImportResult, error) {
	f.called = true
	f.doc = doc
	return f.result, f.err
}

type oversizedImportTest struct {
	*fakeImporter
	receivedLimit int64
}

func (f *oversizedImportTest) ImportReader(_ context.Context, _ int64, _ io.Reader, maxBytes int64) (storage.ImportResult, error) {
	f.receivedLimit = maxBytes
	return storage.ImportResult{}, healthimport.ErrTooLarge
}

func TestHealth(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	New(nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", got)
	}

	var body struct {
		Status  string `json:"status"`
		Service string `json:"service"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "ok" || body.Service != "hex" {
		t.Fatalf("unexpected health response: %+v", body)
	}
}

func TestHealthRejectsOtherMethods(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()

	New(nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestUnknownRoute(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/not-found", nil)
	rec := httptest.NewRecorder()

	New(nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestImportCreated(t *testing.T) {
	importer := &fakeImporter{result: storage.ImportResult{
		ID: 7, SHA256: strings.Repeat("a", 64), WorkoutCount: 1,
	}}
	req := httptest.NewRequest(http.MethodPost, "/api/imports", strings.NewReader(syntheticExport))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	rec := httptest.NewRecorder()

	New(importer).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !importer.called || len(importer.doc.Workouts) != 1 {
		t.Fatal("expected decoded document to be passed to importer")
	}
	var body storage.ImportResult
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ID != 7 || body.WorkoutCount != 1 || body.Duplicate {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestImportDuplicateReturnsOK(t *testing.T) {
	importer := &fakeImporter{result: storage.ImportResult{
		ID: 7, SHA256: strings.Repeat("b", 64), Duplicate: true, WorkoutCount: 1,
	}}
	req := httptest.NewRequest(http.MethodPost, "/api/imports", strings.NewReader(syntheticExport))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	New(importer).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestImportRejectsWrongContentType(t *testing.T) {
	importer := &fakeImporter{}
	req := httptest.NewRequest(http.MethodPost, "/api/imports", strings.NewReader(syntheticExport))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()

	New(importer).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnsupportedMediaType || importer.called {
		t.Fatalf("status = %d, called = %t", rec.Code, importer.called)
	}
}

func TestImportRejectsInvalidJSON(t *testing.T) {
	importer := &fakeImporter{}
	req := httptest.NewRequest(http.MethodPost, "/api/imports", strings.NewReader("{"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	New(importer).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest || importer.called {
		t.Fatalf("status = %d, called = %t", rec.Code, importer.called)
	}
}

func TestImportEnforcesBodyLimit(t *testing.T) {
	importer := &oversizedImportTest{fakeImporter: &fakeImporter{}}
	req := httptest.NewRequest(http.MethodPost, "/api/imports", strings.NewReader("synthetic oversized request"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	New(importer).ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge || importer.called || importer.receivedLimit != maxImportBytes {
		t.Fatalf("status = %d, called = %t, limit = %d", rec.Code, importer.called, importer.receivedLimit)
	}
}

func TestImportStorageFailureDoesNotLeakDetails(t *testing.T) {
	importer := &fakeImporter{err: errors.New("private filesystem path")}
	req := httptest.NewRequest(http.MethodPost, "/api/imports", strings.NewReader(syntheticExport))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	New(importer).ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "private filesystem path") {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestImportUnavailableStore(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/imports", strings.NewReader(syntheticExport))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	New(nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestMetricsExposeBuildInfo(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()

	New(nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	for _, want := range []string{
		"# TYPE hex_build_info gauge",
		`hex_build_info{version="dev",commit="unknown",build_time="unknown"} 1`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("metrics response does not contain %q: %s", want, rec.Body.String())
		}
	}
}

func TestProfileAPIGetAndUpdate(t *testing.T) {
	profile := storage.Profile{ID: 1, Name: "Synthetic Runner", ActivityFocus: "running", DistanceUnit: "km", Timezone: "UTC", WeeklyRunGoal: 3, WeeklyDistanceGoalKM: 18, AnnualDistanceGoalKM: 1000}
	server := New(&profileTestServer{fakeImporter: &fakeImporter{}, fakeProfileStore: &fakeProfileStore{profile: profile}})
	get := httptest.NewRecorder()
	server.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/profile", nil))
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "Synthetic Runner") {
		t.Fatalf("GET status=%d body=%s", get.Code, get.Body.String())
	}

	body := `{"name":"Another Runner","distance_unit":"mi","timezone":"UTC","weekly_run_goal":4,"weekly_distance_goal_km":25,"annual_distance_goal_km":1200}`
	put := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/profile", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	server.ServeHTTP(put, req)
	if put.Code != http.StatusOK || !strings.Contains(put.Body.String(), "Another Runner") {
		t.Fatalf("PUT status=%d body=%s", put.Code, put.Body.String())
	}
}

func TestProfileAPIRejectsUnknownFields(t *testing.T) {
	server := New(&profileTestServer{fakeImporter: &fakeImporter{}, fakeProfileStore: &fakeProfileStore{}})
	req := httptest.NewRequest(http.MethodPut, "/api/profile", strings.NewReader(`{"name":"Runner","unexpected":true}`))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
