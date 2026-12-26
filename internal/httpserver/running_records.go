package httpserver

import (
	"context"
	"net/http"

	"github.com/shejby/hex/internal/storage"
)

type runningRecordsResponse struct {
	TotalRuns             int      `json:"total_runs"`
	LongestDistanceKM     *float64 `json:"longest_distance_km,omitempty"`
	LongestDistanceDate   string   `json:"longest_distance_date,omitempty"`
	FastestPaceSecondsKM  *float64 `json:"fastest_pace_seconds_per_km,omitempty"`
	FastestPaceDate       string   `json:"fastest_pace_date,omitempty"`
	LongestDurationSecond *float64 `json:"longest_duration_seconds,omitempty"`
	LongestDurationDate   string   `json:"longest_duration_date,omitempty"`
}

func runningRecords(reader Reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if reader == nil {
			writeError(w, http.StatusServiceUnavailable, "running records storage is unavailable")
			return
		}
		if aggregateReader, ok := reader.(interface {
			RunningRecords(context.Context) (storage.RunningRecords, error)
		}); ok {
			records, err := aggregateReader.RunningRecords(r.Context())
			if err != nil {
				writeReadError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, runningRecordsResponse{
				TotalRuns:               records.TotalRuns,
				LongestDistanceKM:      records.LongestDistanceKM,
				LongestDistanceDate:    records.LongestDistanceDate,
				FastestPaceSecondsKM:   records.FastestPaceSecondsKM,
				FastestPaceDate:        records.FastestPaceDate,
				LongestDurationSecond:  records.LongestDurationSeconds,
				LongestDurationDate:    records.LongestDurationDate,
			})
			return
		}
		workouts, err := allWorkouts(r.Context(), reader, "")
		if err != nil {
			writeReadError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, calculateRunningRecords(workouts))
	}
}

func calculateRunningRecords(workouts []storage.WorkoutSummary) runningRecordsResponse {
	var result runningRecordsResponse
	for _, workout := range workouts {
		if !isRunning(workout.Type) {
			continue
		}
		result.TotalRuns++
		distance := distanceKM(workout.Distance, workout.DistanceUnit)
		if distance > 0 && (result.LongestDistanceKM == nil || distance > *result.LongestDistanceKM) {
			value := distance
			result.LongestDistanceKM = &value
			result.LongestDistanceDate = workout.StartDate
		}
		if workout.Duration != nil && *workout.Duration > 0 {
			if result.LongestDurationSecond == nil || *workout.Duration > *result.LongestDurationSecond {
				value := *workout.Duration
				result.LongestDurationSecond = &value
				result.LongestDurationDate = workout.StartDate
			}
			if distance > 0 {
				pace := *workout.Duration / distance
				if result.FastestPaceSecondsKM == nil || pace < *result.FastestPaceSecondsKM {
					value := pace
					result.FastestPaceSecondsKM = &value
					result.FastestPaceDate = workout.StartDate
				}
			}
		}
	}
	return result
}
