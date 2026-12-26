package httpserver

import (
	"testing"

	"github.com/shejby/hex/internal/storage"
)

func TestCalculateRunningRecords(t *testing.T) {
	five, ten, miles := 5.0, 10.0, 3.1
	oneHour, fortyMinutes, thirtyMinutes := 3600.0, 2400.0, 1800.0
	got := calculateRunningRecords([]storage.WorkoutSummary{
		{Type: "running", StartDate: "2026-01-01T10:00:00Z", Distance: &five, DistanceUnit: "km", Duration: &oneHour},
		{Type: "HKWorkoutActivityTypeRunning", StartDate: "2026-02-01T10:00:00Z", Distance: &ten, DistanceUnit: "km", Duration: &fortyMinutes},
		{Type: "running", StartDate: "2026-03-01T10:00:00Z", Distance: &miles, DistanceUnit: "mi", Duration: &thirtyMinutes},
		{Type: "walking", StartDate: "2026-04-01T10:00:00Z", Distance: &ten, DistanceUnit: "km", Duration: &oneHour},
	})
	if got.TotalRuns != 3 {
		t.Fatalf("TotalRuns = %d, want 3", got.TotalRuns)
	}
	if got.LongestDistanceKM == nil || *got.LongestDistanceKM != 10 || got.LongestDistanceDate != "2026-02-01T10:00:00Z" {
		t.Fatalf("longest distance = %+v", got)
	}
	if got.LongestDurationSecond == nil || *got.LongestDurationSecond != 3600 || got.LongestDurationDate != "2026-01-01T10:00:00Z" {
		t.Fatalf("longest duration = %+v", got)
	}
	if got.FastestPaceSecondsKM == nil || *got.FastestPaceSecondsKM > 240.1 || *got.FastestPaceSecondsKM < 239.9 {
		t.Fatalf("fastest pace = %+v, want 240 seconds/km", got.FastestPaceSecondsKM)
	}
}

func TestCalculateRunningRecordsEmptyAndMissingMetrics(t *testing.T) {
	got := calculateRunningRecords([]storage.WorkoutSummary{
		{Type: "running"},
		{Type: "cycling"},
	})
	if got.TotalRuns != 1 || got.LongestDistanceKM != nil || got.FastestPaceSecondsKM != nil || got.LongestDurationSecond != nil {
		t.Fatalf("unexpected empty/missing-metrics records: %+v", got)
	}
}
