package healthimport

import (
	"strings"
	"testing"
)

func TestStreamFullExport(t *testing.T) {
	var workouts []Workout
	doc, count, err := Stream(strings.NewReader(`{
		"export_date":"2001-02-03T04:05:06Z",
		"date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},
		"metrics":[{"samples":[1,2,{"nested":true}]}],
		"workouts":[
			{"id":"run-1","type":"running","start_date":"2001-02-02T08:00:00Z","end_date":"2001-02-02T08:30:00Z","route":[{"lat":1,"lon":2}]},
			{"id":"run-2","type":"running","start_date":"2001-02-03T08:00:00Z","end_date":"2001-02-03T08:30:00Z"}
		],
		"metadata":{"future":{"ignored":true}}
	}`), func(workout Workout) error {
		workouts = append(workouts, workout)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 || len(workouts) != 2 || doc.ExportDate == "" {
		t.Fatalf("count=%d workouts=%d doc=%+v", count, len(workouts), doc)
	}
	if doc.Raw != nil || doc.Workouts != nil {
		t.Fatal("streaming decoder should not retain the complete source or workout collection")
	}
}

func TestStreamRejectsUnsupportedEnvelope(t *testing.T) {
	for _, payload := range []string{
		`{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},"metrics":{}}`,
		`{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},"metrics":[],"sync_type":"incremental"}`,
	} {
		if _, _, err := Stream(strings.NewReader(payload), nil); err == nil {
			t.Fatalf("expected unsupported format for %s", payload)
		}
	}
}

func TestStreamRejectsInvalidWorkout(t *testing.T) {
	payload := `{"export_date":"2001-02-03T04:05:06Z","date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},"metrics":[],"workouts":[{"id":"run-1","type":"running","start_date":"2001-02-03T08:00:00Z","end_date":"2001-02-02T08:00:00Z"}]}`
	if _, _, err := Stream(strings.NewReader(payload), nil); err == nil {
		t.Fatal("expected invalid workout bounds to be rejected")
	}
}
