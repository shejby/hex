package httpserver

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shejby/hex/internal/storage"
)

func TestRunningEffortTargetsIncludeThirtyKilometres(t *testing.T) {
	found := false
	for i, target := range runningEffortTargets {
		if target.Label == "30K" && target.Meters == 30000 {
			found = i == 11
			break
		}
	}
	if !found {
		t.Fatal("30K target must appear between half marathon and marathon")
	}
	if runningEffortTargets[10].Label != "Half marathon" || runningEffortTargets[12].Label != "Marathon" {
		t.Fatalf("unexpected long-distance target order: %+v", runningEffortTargets[10:])
	}
}

func TestEvaluateEffortSegmentInterpolatesStartTime(t *testing.T) {
	start := time.Date(2026, time.January, 1, 10, 0, 0, 0, time.UTC)
	points := make([]timedGPSPoint, 0, 502)
	for i := 0; i <= 501; i++ {
		points = append(points, timedGPSPoint{
			lat: 50, lon: 14, at: start.Add(time.Duration(i) * time.Second),
			distance: float64(i),
		})
	}
	best := make([]*bestEffort, len(runningEffortTargets))
	evaluateEffortSegment(points, storage.RunningRoute{WorkoutID: 42, StartDate: "2026-01-01T10:00:00Z"}, best)
	if best[0] == nil || best[0].duration != 400 {
		t.Fatalf("400 m effort = %+v, want 400 seconds", best[0])
	}
	if best[0].workoutID != 42 {
		t.Fatalf("workout ID = %d, want 42", best[0].workoutID)
	}
}

func TestHaversineMeters(t *testing.T) {
	// One degree of longitude at the equator is approximately 111.2 km.
	got := haversineMeters(0, 0, 0, 1)
	if got < 111000 || got > 111300 {
		t.Fatalf("haversine distance = %.1f m", got)
	}
}

func TestInaccurateGPSFixDoesNotFragmentLongEffort(t *testing.T) {
	start := time.Date(2026, time.January, 1, 10, 0, 0, 0, time.UTC)
	points := make([]timedGPSPoint, 0, 21100)
	for i := 0; i <= 21100; i++ {
		accuracy := float64(5)
		if i%100 == 50 {
			accuracy = 80
		}
		raw := gpsRoutePoint{HorizontalAccuracy: &accuracy}
		if !gpsPointAccuracyAcceptable(raw) {
			continue
		}
		points = append(points, timedGPSPoint{
			at:       start.Add(time.Duration(i) * time.Second),
			distance: float64(i),
		})
	}
	best := make([]*bestEffort, len(runningEffortTargets))
	evaluateEffortSegment(points, storage.RunningRoute{WorkoutID: 99, StartDate: "2026-01-01T10:00:00Z"}, best)
	halfMarathonIndex := 10
	if best[halfMarathonIndex] == nil {
		t.Fatal("occasional inaccurate GPS fixes must not prevent a half-marathon effort")
	}
	if best[halfMarathonIndex].duration <= 0 {
		t.Fatalf("half-marathon duration = %v, want positive duration", best[halfMarathonIndex].duration)
	}
}

func TestGPSPointAccuracyAcceptsMissingAndGoodAccuracy(t *testing.T) {
	good := 25.0
	if !gpsPointAccuracyAcceptable(gpsRoutePoint{HorizontalAccuracy: &good}) {
		t.Fatal("expected 25 m accuracy to be accepted")
	}
	if !gpsPointAccuracyAcceptable(gpsRoutePoint{}) {
		t.Fatal("missing accuracy should remain accepted")
	}
}

type staticRunningRouteReader struct {
	routes []storage.RunningRoute
}

func (r staticRunningRouteReader) ListRunningRoutes(context.Context) ([]storage.RunningRoute, error) {
	return r.routes, nil
}

func (staticRunningRouteReader) ListImports(context.Context, int, int) ([]storage.ImportRecord, storage.Page, error) {
	return nil, storage.Page{}, nil
}

func (staticRunningRouteReader) ListWorkouts(context.Context, int, int, string, string) ([]storage.WorkoutSummary, storage.Page, error) {
	return nil, storage.Page{}, nil
}

func (staticRunningRouteReader) GetWorkout(context.Context, int64) (storage.WorkoutDetail, error) {
	return storage.WorkoutDetail{}, nil
}

func TestRunningEffortsKeepsRouteWithFifteenSecondGPSCadence(t *testing.T) {
	start := time.Date(2026, time.January, 1, 10, 0, 0, 0, time.UTC)
	route := make([]gpsRoutePoint, 0, 212)
	for i := 0; i <= 211; i++ {
		route = append(route, gpsRoutePoint{
			Latitude:  50 + float64(i)*0.0009,
			Longitude: 14,
			Timestamp: start.Add(time.Duration(i) * 15 * time.Second).Format(time.RFC3339Nano),
		})
	}
	raw, err := json.Marshal(route)
	if err != nil {
		t.Fatal(err)
	}
	reader := staticRunningRouteReader{routes: []storage.RunningRoute{{
		WorkoutID: 7, StartDate: start.Format(time.RFC3339), RouteJSON: raw,
	}}}
	response := httptest.NewRecorder()
	runningEfforts(reader)(response, httptest.NewRequest("GET", "/api/running/efforts", nil))
	if response.Code != 200 {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var efforts []runningEffortResponse
	if err := json.Unmarshal(response.Body.Bytes(), &efforts); err != nil {
		t.Fatal(err)
	}
	for _, effort := range efforts {
		if effort.Label == "Half marathon" {
			return
		}
	}
	t.Fatalf("expected half-marathon effort from 15-second GPS cadence, got %s", response.Body.String())
}
