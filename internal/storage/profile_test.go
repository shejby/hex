package storage

import (
	"context"
	"path/filepath"
	"testing"
)

func TestProfileDefaultsAndUpdate(t *testing.T) {
	root := privateTempDir(t)
	store, err := Open(context.Background(), filepath.Join(root, "hex.db"), filepath.Join(root, "imports"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	p, err := store.GetProfile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 1 || p.ActivityFocus != "running" || p.DistanceUnit != "km" || p.WeeklyRunGoal != 3 || p.WeeklyDistanceGoalKM != 18 || p.LongRunGoalKM != 12 || p.AnnualDistanceGoalKM != 1000 || p.OnboardingComplete {
		t.Fatalf("unexpected defaults: %+v", p)
	}
	p.Name = "Synthetic Runner"
	p.Timezone = "UTC"
	p.DistanceUnit = "mi"
	p.WeeklyRunGoal = 4
	p.WeeklyDistanceGoalKM = 25
	p.LongRunGoalKM = 16
	p.AnnualDistanceGoalKM = 1200
	updated, err := store.UpdateProfile(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Synthetic Runner" || updated.DistanceUnit != "mi" || updated.WeeklyRunGoal != 4 || updated.LongRunGoalKM != 16 || updated.OnboardingComplete {
		t.Fatalf("unexpected update: %+v", updated)
	}
	if err := store.CompleteOnboarding(context.Background()); err != nil {
		t.Fatal(err)
	}
	completed, err := store.GetProfile(context.Background())
	if err != nil || !completed.OnboardingComplete {
		t.Fatalf("onboarding completion=%t err=%v", completed.OnboardingComplete, err)
	}
	p.Timezone = "not/a-timezone"
	if _, err := store.UpdateProfile(context.Background(), p); err == nil {
		t.Fatal("expected invalid timezone")
	}
}
