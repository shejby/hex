package readiness

import "testing"

func TestCompleteStrongRecoveryRecommendsLong(t *testing.T) {
	got := Calculate(Input{SleepHours: 8, BaselineSleepHours: 7.5, HRV: 65, BaselineHRV: 60, RestingHR: 48, BaselineRestingHR: 50, LoadRatio: 1.05})
	if got.Recommendation != "LONG" {
		t.Fatalf("recommendation=%q, want LONG", got.Recommendation)
	}
	if got.SleepScore == nil || got.Readiness == nil || got.Confidence != 100 {
		t.Fatalf("incomplete result: %+v", got)
	}
}

func TestMissingSignalsNeverRecommendHardOrLong(t *testing.T) {
	got := Calculate(Input{SleepHours: 8, BaselineSleepHours: 7.5, LoadRatio: 1})
	if got.Recommendation != "EASY" {
		t.Fatalf("recommendation=%q, want EASY", got.Recommendation)
	}
	if got.Confidence != 50 || len(got.Missing) != 2 {
		t.Fatalf("unexpected completeness: %+v", got)
	}
}

func TestPoorRecoveryCanRecommendSkip(t *testing.T) {
	got := Calculate(Input{SleepHours: 4, BaselineSleepHours: 8, HRV: 30, BaselineHRV: 60, RestingHR: 65, BaselineRestingHR: 50, LoadRatio: 1.8})
	if got.Recommendation != "SKIP" {
		t.Fatalf("recommendation=%q, want SKIP", got.Recommendation)
	}
}

func TestSleepScoreIndependentOfOtherSignals(t *testing.T) {
	got := Calculate(Input{SleepHours: 6, BaselineSleepHours: 8})
	if got.SleepScore == nil || *got.SleepScore != 75 {
		t.Fatalf("sleep score=%v, want 75", got.SleepScore)
	}
	if got.Readiness == nil {
		t.Fatalf("readiness should be available from sleep alone: %+v", got)
	}
}

func TestZeroRecentLoadIsStillAnAvailableSignal(t *testing.T) {
	got := Calculate(Input{LoadAvailable: true, LoadRatio: 0})
	if got.Confidence != 25 || len(got.Available) != 1 || got.Available[0] != "training_load" {
		t.Fatalf("zero load was not counted as available: %+v", got)
	}
	if got.Readiness == nil || *got.Readiness != 100 {
		t.Fatalf("zero load score=%v, want 100", got.Readiness)
	}
}
