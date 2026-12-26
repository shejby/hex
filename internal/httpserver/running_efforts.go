package httpserver

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/shejby/hex/internal/storage"
)

type runningEffortTarget struct {
	Label  string
	Meters float64
}

var runningEffortTargets = []runningEffortTarget{
	{Label: "400 m", Meters: 400},
	{Label: "½ mile", Meters: 804.672},
	{Label: "1K", Meters: 1000},
	{Label: "1 mile", Meters: 1609.344},
	{Label: "2 mile", Meters: 3218.688},
	{Label: "5K", Meters: 5000},
	{Label: "10K", Meters: 10000},
	{Label: "15K", Meters: 15000},
	{Label: "10 mile", Meters: 16093.44},
	{Label: "20K", Meters: 20000},
	{Label: "Half marathon", Meters: 21097.5},
	{Label: "30K", Meters: 30000},
	{Label: "Marathon", Meters: 42195},
}

type runningEffortResponse struct {
	Label            string  `json:"label"`
	DistanceMeters   float64 `json:"distance_meters"`
	DurationSeconds  float64 `json:"duration_seconds"`
	PaceSecondsPerKM float64 `json:"pace_seconds_per_km"`
	Date             string  `json:"date"`
	WorkoutID        int64   `json:"workout_id"`
}

type gpsRoutePoint struct {
	Latitude           float64  `json:"latitude"`
	Longitude          float64  `json:"longitude"`
	Timestamp          string   `json:"timestamp"`
	HorizontalAccuracy *float64 `json:"horizontal_accuracy"`
}

type timedGPSPoint struct {
	lat      float64
	lon      float64
	at       time.Time
	distance float64
}

type bestEffort struct {
	duration  float64
	date      string
	workoutID int64
}

func runningEfforts(reader Reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routeReader, ok := reader.(interface {
			ListRunningRoutes(context.Context) ([]storage.RunningRoute, error)
		})
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "running route storage is unavailable")
			return
		}
		cache, cacheEnabled := reader.(interface {
			GetRunningEffortsCache(context.Context) ([]byte, bool, error)
			SetRunningEffortsCache(context.Context, []byte) error
		})
		if cacheEnabled {
			if payload, found, cacheErr := cache.GetRunningEffortsCache(r.Context()); cacheErr == nil && found {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(payload)
				return
			}
		}
		routes, err := routeReader.ListRunningRoutes(r.Context())
		if err != nil {
			writeReadError(w, err)
			return
		}
		best := make([]*bestEffort, len(runningEffortTargets))
		for _, route := range routes {
			var raw []gpsRoutePoint
			if err := json.Unmarshal(route.RouteJSON, &raw); err != nil {
				continue
			}
			points := make([]timedGPSPoint, 0, len(raw))
			for _, point := range raw {
				at, err := time.Parse(time.RFC3339Nano, point.Timestamp)
				if err != nil || math.IsNaN(point.Latitude) || math.IsNaN(point.Longitude) ||
					point.Latitude < -90 || point.Latitude > 90 || point.Longitude < -180 || point.Longitude > 180 {
					evaluateEffortSegment(points, route, best)
					points = points[:0]
					continue
				}
				if !gpsPointAccuracyAcceptable(point) {
					// An inaccurate fix is not safe to use, but it must not split an
					// otherwise continuous route. The next valid point is still checked
					// against the previous accepted point for time gaps and GPS jumps.
					continue
				}
				if len(points) > 0 {
					previous := points[len(points)-1]
					seconds := at.Sub(previous.at).Seconds()
					meters := haversineMeters(previous.lat, previous.lon, point.Latitude, point.Longitude)
					// Ignore out-of-order timestamps and isolated GPS jumps. They are
					// bad samples, not evidence that the route itself ended.
					if seconds <= 0 || meters > 15*seconds {
						continue
					}
					// A gap longer than 30 seconds is a real discontinuity; do not
					// bridge pauses or missing sections of the route.
					if seconds > 30 {
						evaluateEffortSegment(points, route, best)
						points = points[:0]
					} else {
						pointDistance := previous.distance + meters
						points = append(points, timedGPSPoint{lat: point.Latitude, lon: point.Longitude, at: at, distance: pointDistance})
						continue
					}
				}
				points = append(points, timedGPSPoint{lat: point.Latitude, lon: point.Longitude, at: at})
			}
			evaluateEffortSegment(points, route, best)
		}
		response := make([]runningEffortResponse, 0, len(runningEffortTargets))
		for i, target := range runningEffortTargets {
			if best[i] == nil {
				continue
			}
			response = append(response, runningEffortResponse{
				Label:            target.Label,
				DistanceMeters:   target.Meters,
				DurationSeconds:  best[i].duration,
				PaceSecondsPerKM: best[i].duration / (target.Meters / 1000),
				Date:             best[i].date,
				WorkoutID:        best[i].workoutID,
			})
		}
		if cacheEnabled {
			if payload, marshalErr := json.Marshal(response); marshalErr == nil {
				_ = cache.SetRunningEffortsCache(r.Context(), payload)
			}
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func evaluateEffortSegment(points []timedGPSPoint, route storage.RunningRoute, best []*bestEffort) {
	if len(points) < 2 {
		return
	}
	for i := 1; i < len(points); i++ {
		end := points[i]
		for targetIndex, target := range runningEffortTargets {
			startDistance := end.distance - target.Meters
			if startDistance < points[0].distance {
				continue
			}
			j := sort.Search(i, func(j int) bool { return points[j+1].distance >= startDistance })
			left, right := points[j], points[j+1]
			span := right.distance - left.distance
			fraction := 0.0
			if span > 0 {
				fraction = (startDistance - left.distance) / span
			}
			startAt := left.at.Add(time.Duration(float64(right.at.Sub(left.at)) * fraction))
			duration := end.at.Sub(startAt).Seconds()
			if duration <= 0 || (best[targetIndex] != nil && duration >= best[targetIndex].duration) {
				continue
			}
			best[targetIndex] = &bestEffort{duration: duration, date: route.StartDate, workoutID: route.WorkoutID}
		}
	}
}

func haversineMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371000
	toRadians := math.Pi / 180
	dLat := (lat2 - lat1) * toRadians
	dLon := (lon2 - lon1) * toRadians
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*toRadians)*math.Cos(lat2*toRadians)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadius * math.Asin(math.Sqrt(a))
}

func gpsPointAccuracyAcceptable(point gpsRoutePoint) bool {
	return point.HorizontalAccuracy == nil ||
		(*point.HorizontalAccuracy >= 0 && *point.HorizontalAccuracy <= 50)
}
