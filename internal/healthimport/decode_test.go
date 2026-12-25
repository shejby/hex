package healthimport

import (
	"errors"
	"strings"
	"testing"
)

const syntheticExport = `{
  "export_date": "2001-02-03T04:05:06Z",
  "date_range": {
    "start": "2001-02-01T00:00:00Z",
    "end": "2001-02-04T00:00:00Z",
    "days": 3
  },
  "metrics": [],
  "category_metrics": [],
  "sleep_summaries": [],
  "workouts": [
    {
      "id": "synthetic-workout-001",
      "type": "running",
      "display_name": "Synthetic Run",
      "start_date": "2001-02-03T03:00:00Z",
      "end_date": "2001-02-03T03:30:00Z",
      "distance": 5000,
      "distance_unit": "m",
      "duration": 1800,
      "energy": 250,
      "energy_unit": "kcal",
      "source": {"name": "Synthetic Device"},
      "heart_rate": {"samples": []},
      "metrics": [],
      "events": [],
      "route": []
    }
  ],
  "metadata": {"export_format": "synthetic-test"}
}`

func TestDecodeFullExport(t *testing.T) {
	doc, err := Decode(strings.NewReader(syntheticExport), 1<<20)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if doc.ExportDate == "" || len(doc.Workouts) != 1 {
		t.Fatalf("unexpected decoded document: export date present=%t, workouts=%d", doc.ExportDate != "", len(doc.Workouts))
	}
	if doc.Workouts[0].ID != "synthetic-workout-001" {
		t.Fatalf("unexpected workout id: %q", doc.Workouts[0].ID)
	}
	if len(doc.Raw) == 0 {
		t.Fatal("expected original JSON bytes to be retained")
	}
}

func TestDecodeRejectsSimplifiedSyncFormat(t *testing.T) {
	payload := `{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},"sync_type":"incremental","metrics":{}}`
	_, err := Decode(strings.NewReader(payload), 1<<20)
	if !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("Decode() error = %v, want ErrUnsupportedFormat", err)
	}
}

func TestDecodeRejectsInvalidDateRange(t *testing.T) {
	payload := strings.Replace(syntheticExport, "2001-02-04T00:00:00Z", "2001-01-01T00:00:00Z", 1)
	_, err := Decode(strings.NewReader(payload), 1<<20)
	if err == nil || !strings.Contains(err.Error(), "date_range.end") {
		t.Fatalf("Decode() error = %v, want date range error", err)
	}
}

func TestDecodeRejectsInvalidWorkoutBounds(t *testing.T) {
	payload := strings.Replace(syntheticExport, "2001-02-03T03:30:00Z", "2001-02-03T02:30:00Z", 1)
	_, err := Decode(strings.NewReader(payload), 1<<20)
	if err == nil || !strings.Contains(err.Error(), "workouts[0].end_date") {
		t.Fatalf("Decode() error = %v, want workout bounds error", err)
	}
}

func TestDecodeEnforcesSizeLimit(t *testing.T) {
	_, err := Decode(strings.NewReader(syntheticExport), 32)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Decode() error = %v, want ErrTooLarge", err)
	}
}

func TestDecodeIgnoresUnknownFields(t *testing.T) {
	payload := strings.Replace(syntheticExport, `"metadata": {`, `"future_extension": {"ignored": true}, "metadata": {`, 1)
	if _, err := Decode(strings.NewReader(payload), 1<<20); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
}
