package storage

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/shejby/hex/internal/healthimport"
)

func TestRunningSQLAggregatesAndCacheInvalidation(t *testing.T) {
	ctx := context.Background()
	root := privateTempDir(t)
	store, err := Open(ctx, filepath.Join(root, "hex.db"), filepath.Join(root, "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	fiveKM, tenKM, oneMile := 5.0, 10.0, 1.0
	thirtyMinutes, oneHour, tenMinutes := 1800.0, 3600.0, 600.0
	doc := healthimport.Document{
		Raw: []byte("first running aggregate fixture"),
		Workouts: []healthimport.Workout{
			{ID: "run-5k", Type: "running", StartDate: "2001-02-02T08:00:00Z", EndDate: "2001-02-02T08:30:00Z", Distance: &fiveKM, DistanceUnit: "km", Duration: &thirtyMinutes},
			{ID: "run-10k", Type: "HKWorkoutActivityTypeRunning", StartDate: "2001-02-03T08:00:00Z", EndDate: "2001-02-03T09:00:00Z", Distance: &tenKM, DistanceUnit: "km", Duration: &oneHour},
			{ID: "ride", Type: "cycling", StartDate: "2001-02-03T10:00:00Z", EndDate: "2001-02-03T10:10:00Z", Distance: &oneMile, DistanceUnit: "mi", Duration: &tenMinutes},
			{ID: "run-no-distance", Type: "running", StartDate: "2001-02-04T08:00:00Z", EndDate: "2001-02-04T08:30:00Z"},
		},
	}
	if _, err := store.Import(ctx, doc); err != nil {
		t.Fatal(err)
	}

	records, err := store.RunningRecords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if records.TotalRuns != 3 || records.LongestDistanceKM == nil || *records.LongestDistanceKM != 10 {
		t.Fatalf("unexpected SQL running records: %+v", records)
	}
	if records.FastestPaceSecondsKM == nil || *records.FastestPaceSecondsKM != 360 {
		t.Fatalf("fastest pace = %v, want 360 seconds/km", records.FastestPaceSecondsKM)
	}
	if records.LongestDurationSeconds == nil || *records.LongestDurationSeconds != 3600 {
		t.Fatalf("longest duration = %v, want 3600 seconds", records.LongestDurationSeconds)
	}

	weeks, err := store.AggregateRunningWeeks(ctx, []RunningWeekRange{{
		Key: "2001-01-29", Start: "2001-01-29T00:00:00Z", End: "2001-02-05T00:00:00Z",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(weeks) != 1 || weeks[0].Runs != 3 || weeks[0].DistanceKM != 15 {
		t.Fatalf("unexpected SQL weekly aggregate: %+v", weeks)
	}

	year, err := store.AggregateRunningWeeks(ctx, []RunningWeekRange{{
		Key: "2001", Start: "2001-01-01T00:00:00Z", End: "2002-01-01T00:00:00Z",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(year) != 1 || year[0].Runs != 3 || year[0].DistanceKM != 15 {
		t.Fatalf("unexpected SQL annual aggregate: %+v", year)
	}

	activities, lastRun, latestLong, err := store.RunningProgress(ctx, "2001-02-01T00:00:00Z", "2001-02-05T00:00:00Z", 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(activities) != 3 || lastRun != "2001-02-04T08:00:00Z" || latestLong == nil || latestLong.DistanceKM != 10 {
		t.Fatalf("unexpected progress: activities=%+v last=%q long=%+v", activities, lastRun, latestLong)
	}
	if err := store.SetRunningAnalyticsCache(ctx, "Europe/Prague", []byte(`{"cached":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := store.SetRunningEffortsCache(ctx, []byte(`[]`)); err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.GetRunningAnalyticsCache(ctx, "Europe/Prague"); err != nil || !found {
		t.Fatalf("analytics cache not found: found=%v err=%v", found, err)
	}
	if _, found, err := store.GetRunningEffortsCache(ctx); err != nil || !found {
		t.Fatalf("efforts cache not found: found=%v err=%v", found, err)
	}

	next := healthimport.Document{
		Raw: []byte("second import invalidates cache"),
		Workouts: []healthimport.Workout{{
			ID: "run-next", Type: "running", StartDate: "2001-02-04T08:00:00Z",
			EndDate: "2001-02-04T08:20:00Z",
		}},
	}
	if _, err := store.Import(ctx, next); err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.GetRunningAnalyticsCache(ctx, "Europe/Prague"); err != nil || found {
		t.Fatalf("analytics cache survived import: found=%v err=%v", found, err)
	}
	if _, found, err := store.GetRunningEffortsCache(ctx); err != nil || found {
		t.Fatalf("efforts cache survived import: found=%v err=%v", found, err)
	}
}
