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

type gpsDiagnosticsWorkout struct {
	WorkoutID                   int64   `json:"workout_id"`
	Date                        string  `json:"date"`
	TotalSamples                int     `json:"total_samples"`
	ValidSamples                int     `json:"valid_samples"`
	AcceptedSamples             int     `json:"accepted_samples"`
	RejectedAccuracy            int     `json:"rejected_accuracy"`
	RejectedTimestamp           int     `json:"rejected_timestamp"`
	RejectedCoordinates         int     `json:"rejected_coordinates"`
	RejectedOutOfOrder          int     `json:"rejected_out_of_order"`
	RejectedJumps               int     `json:"rejected_jumps"`
	GapBreaks                   int     `json:"gap_breaks"`
	MedianIntervalSeconds       float64 `json:"median_interval_seconds"`
	P90IntervalSeconds          float64 `json:"p90_interval_seconds"`
	P99IntervalSeconds          float64 `json:"p99_interval_seconds"`
	LongestGapSeconds           float64 `json:"longest_gap_seconds"`
	ReconstructedDistanceMeters float64 `json:"reconstructed_distance_meters"`
	LongestContinuousMeters     float64 `json:"longest_continuous_meters"`
}

type gpsDiagnosticsResponse struct {
	Workouts              []gpsDiagnosticsWorkout `json:"workouts"`
	TotalWorkouts         int                     `json:"total_workouts"`
	TotalSamples          int                     `json:"total_samples"`
	MedianIntervalSeconds float64                 `json:"median_interval_seconds"`
	P90IntervalSeconds    float64                 `json:"p90_interval_seconds"`
	P99IntervalSeconds    float64                 `json:"p99_interval_seconds"`
	LongestGapSeconds     float64                 `json:"longest_gap_seconds"`
}

func runningDiagnostics(reader Reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routeReader, ok := reader.(interface {
			ListRunningRoutes(context.Context) ([]storage.RunningRoute, error)
		})
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "running route storage is unavailable")
			return
		}
		routes, err := routeReader.ListRunningRoutes(r.Context())
		if err != nil {
			writeReadError(w, err)
			return
		}
		response := gpsDiagnosticsResponse{Workouts: make([]gpsDiagnosticsWorkout, 0, len(routes))}
		var allIntervals []float64
		for _, route := range routes {
			var raw []gpsRoutePoint
			if err := json.Unmarshal(route.RouteJSON, &raw); err != nil {
				continue
			}
			d := gpsDiagnosticsWorkout{WorkoutID: route.WorkoutID, Date: route.StartDate, TotalSamples: len(raw)}
			var intervals []float64
			var previousRaw *timedGPSPoint
			var previousAccepted *timedGPSPoint
			var segmentDistance float64
			for _, point := range raw {
				at, parseErr := time.Parse(time.RFC3339Nano, point.Timestamp)
				if parseErr != nil {
					d.RejectedTimestamp++
					previousAccepted = nil
					segmentDistance = 0
					continue
				}
				if math.IsNaN(point.Latitude) || math.IsNaN(point.Longitude) ||
					point.Latitude < -90 || point.Latitude > 90 || point.Longitude < -180 || point.Longitude > 180 {
					d.RejectedCoordinates++
					previousAccepted = nil
					segmentDistance = 0
					continue
				}
				current := timedGPSPoint{lat: point.Latitude, lon: point.Longitude, at: at}
				d.ValidSamples++
				if previousRaw != nil {
					seconds := at.Sub(previousRaw.at).Seconds()
					if seconds > 0 {
						intervals = append(intervals, seconds)
						allIntervals = append(allIntervals, seconds)
						if seconds > d.LongestGapSeconds {
							d.LongestGapSeconds = seconds
						}
					}
				}
				previousRaw = &current
				if !gpsPointAccuracyAcceptable(point) {
					d.RejectedAccuracy++
					continue
				}
				if previousAccepted != nil {
					seconds := at.Sub(previousAccepted.at).Seconds()
					if seconds <= 0 {
						d.RejectedOutOfOrder++
						continue
					}
					if seconds > 10 {
						d.GapBreaks++
						if segmentDistance > d.LongestContinuousMeters {
							d.LongestContinuousMeters = segmentDistance
						}
						segmentDistance = 0
						previousAccepted = &current
						d.AcceptedSamples++
						continue
					}
					meters := haversineMeters(previousAccepted.lat, previousAccepted.lon, current.lat, current.lon)
					if meters > 15*seconds {
						d.RejectedJumps++
						continue
					}
					segmentDistance += meters
					d.ReconstructedDistanceMeters += meters
				}
				previousAccepted = &current
				d.AcceptedSamples++
			}
			if segmentDistance > d.LongestContinuousMeters {
				d.LongestContinuousMeters = segmentDistance
			}
			d.MedianIntervalSeconds = percentile(intervals, 0.50)
			d.P90IntervalSeconds = percentile(intervals, 0.90)
			d.P99IntervalSeconds = percentile(intervals, 0.99)
			response.TotalSamples += d.TotalSamples
			response.Workouts = append(response.Workouts, d)
		}
		response.TotalWorkouts = len(response.Workouts)
		response.MedianIntervalSeconds = percentile(allIntervals, 0.50)
		response.P90IntervalSeconds = percentile(allIntervals, 0.90)
		response.P99IntervalSeconds = percentile(allIntervals, 0.99)
		for _, d := range response.Workouts {
			if d.LongestGapSeconds > response.LongestGapSeconds {
				response.LongestGapSeconds = d.LongestGapSeconds
			}
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	index := int(math.Ceil(p*float64(len(sorted)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return math.Round(sorted[index]*100) / 100
}
