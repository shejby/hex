package httpserver

import "testing"

func TestSummarizeRunningBucketCountsConsistentWeeks(t *testing.T) {
	bucket := &runningBucket{
		runs:       5,
		distanceKM: 32.5,
		weeks: map[string]int{
			"2026-01-05": 2,
			"2026-01-12": 1,
			"2026-01-19": 2,
		},
	}
	got := summarizeRunningBucket("2026", bucket)
	if got.Runs != 5 || got.DistanceKM != 32.5 || got.ActiveWeeks != 3 || got.GoalWeeks != 2 {
		t.Fatalf("unexpected summary: %+v", got)
	}
}

func TestSummarizeRunningBucketEmptyPeriod(t *testing.T) {
	got := summarizeRunningBucket("2026-01", &runningBucket{weeks: map[string]int{}})
	if got.Period != "2026-01" || got.Runs != 0 || got.ActiveWeeks != 0 || got.GoalWeeks != 0 {
		t.Fatalf("unexpected empty summary: %+v", got)
	}
}
