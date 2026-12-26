package httpserver

import (
	"testing"
	"time"
)

func TestWeekStartUsesMondayInLocalTimezone(t *testing.T) {
	location, err := time.LoadLocation("Europe/Prague")
	if err != nil {
		t.Fatal(err)
	}
	value := time.Date(2026, time.March, 29, 12, 0, 0, 0, location)
	got := weekStart(value)
	if got.Weekday() != time.Monday || got.Hour() != 0 || got.Day() != 23 {
		t.Fatalf("weekStart(%v) = %v, want Monday midnight before DST transition", value, got)
	}
}

func TestRunningTypeAndDistanceNormalization(t *testing.T) {
	meters, miles, unknown := 5000.0, 1.0, 42.0
	if !isRunning("running") || !isRunning("HKWorkoutActivityTypeRunning") || isRunning("walking") {
		t.Fatal("running activity type detection failed")
	}
	if got := distanceKM(&meters, "m"); got != 5 {
		t.Fatalf("meters conversion = %v, want 5", got)
	}
	if got := distanceKM(&miles, "mi"); got < 1.6093 || got > 1.6094 {
		t.Fatalf("miles conversion = %v", got)
	}
	if got := distanceKM(&unknown, "yards"); got != 0 {
		t.Fatalf("unknown unit conversion = %v, want 0", got)
	}
	if got := distanceKM(nil, "km"); got != 0 {
		t.Fatalf("nil distance = %v, want 0", got)
	}
}
