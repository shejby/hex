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

func TestStreamExtractsSleepAndRecoveryMetrics(t *testing.T) {
	payload := `{
		"export_date":"2001-02-03T04:05:06Z",
		"date_range":{"start":"2001-02-01T00:00:00Z","end":"2001-02-04T00:00:00Z"},
		"metrics":[
			{"display_name":"Heart Rate Variability","unit":"ms","data_points":[{"timestamp":"2001-02-02T00:00:00Z","value":42,"unit":"ms"}]},
			{"display_name":"Resting Heart Rate","unit":"bpm","data_points":[{"timestamp":"2001-02-02T00:00:00Z","value":55,"unit":"bpm"}]},
			{"display_name":"Active Energy","unit":"kcal","data_points":[{"timestamp":"2001-02-02T00:00:00Z","value":500,"unit":"kcal"}]}
		],
		"sleep_summaries":[{"session_start":"2001-02-02T22:00:00Z","session_end":"2001-02-03T06:00:00Z","total_sleep_seconds":27000,"awake_seconds":1800,"core_seconds":15000,"deep_seconds":6000,"rem_seconds":6000,"asleep_unspecified_seconds":0,"heart_rate_samples":[{"value":55,"unit":"bpm"}]}],
		"workouts":[]
	}`
	var sleeps []SleepSummary
	var metrics []HealthMetric
	doc, count, err := StreamWithCallbacks(strings.NewReader(payload), StreamCallbacks{
		Sleep: func(value SleepSummary) error {
			sleeps = append(sleeps, value)
			return nil
		},
		Metric: func(value HealthMetric) error {
			metrics = append(metrics, value)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || len(doc.SleepSummaries) != 1 || len(sleeps) != 1 {
		t.Fatalf("count=%d sleep=%d callbacks=%d", count, len(doc.SleepSummaries), len(sleeps))
	}
	if len(doc.HealthMetrics) != 2 || len(metrics) != 2 {
		t.Fatalf("metrics=%d callbacks=%d", len(doc.HealthMetrics), len(metrics))
	}
	if doc.SleepSummaries[0].TotalSleepSeconds != 27000 {
		t.Fatalf("unexpected sleep summary: %+v", doc.SleepSummaries[0])
	}
	if metrics[0].Name != "Heart Rate Variability" || metrics[1].Name != "Resting Heart Rate" {
		t.Fatalf("unexpected recovery metrics: %+v", metrics)
	}
}
