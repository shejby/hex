package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/shejby/hex/internal/storage"
)

const (
	runningStreakMinimum = 2
	runningSummaryWeeks  = 16
)

type runningWeek struct {
	StartDate      string   `json:"start_date"`
	Runs           int      `json:"runs"`
	DistanceKM     float64  `json:"distance_km"`
	Average4WeekKM *float64 `json:"average_4_week_km,omitempty"`
}

type runningSummaryResponse struct {
	Timezone             string        `json:"timezone"`
	Unit                 string        `json:"unit"`
	WeeklyRunGoal        int           `json:"weekly_run_goal"`
	WeeklyDistanceGoalKM float64       `json:"weekly_distance_goal_km"`
	CurrentWeek          runningWeek   `json:"current_week"`
	StreakWeeks          int           `json:"streak_weeks"`
	StreakMinimumRuns    int           `json:"streak_minimum_runs"`
	Weeks                []runningWeek `json:"weeks"`
}

func runningSummary(reader Reader, profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if reader == nil || profiles == nil {
			writeError(w, http.StatusServiceUnavailable, "running summary storage is unavailable")
			return
		}
		profile, err := profiles.GetProfile(r.Context())
		if err != nil {
			writeReadError(w, err)
			return
		}
		location, err := time.LoadLocation(profile.Timezone)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "profile timezone is invalid")
			return
		}

		currentStart := weekStart(time.Now().In(location))
		firstStart := currentStart.AddDate(0, 0, -7*(runningSummaryWeeks-1))
		byWeek := make(map[string]*runningWeek, runningSummaryWeeks)
		weeks := make([]runningWeek, 0, runningSummaryWeeks)
		ranges := make([]storage.RunningWeekRange, 0, runningSummaryWeeks)
		for i := 0; i < runningSummaryWeeks; i++ {
			start := firstStart.AddDate(0, 0, 7*i)
			end := start.AddDate(0, 0, 7)
			key := start.Format("2006-01-02")
			byWeek[key] = &runningWeek{StartDate: key}
			weeks = append(weeks, *byWeek[key])
			ranges = append(ranges, storage.RunningWeekRange{
				Key:   key,
				Start: start.Format(time.RFC3339),
				End:   end.Format(time.RFC3339),
			})
		}
		if aggregateReader, ok := reader.(interface {
			AggregateRunningWeeks(context.Context, []storage.RunningWeekRange) ([]storage.RunningWeekAggregate, error)
		}); ok {
			aggregates, aggregateErr := aggregateReader.AggregateRunningWeeks(r.Context(), ranges)
			if aggregateErr != nil {
				writeReadError(w, aggregateErr)
				return
			}
			for _, aggregate := range aggregates {
				if bucket := byWeek[aggregate.Key]; bucket != nil {
					bucket.Runs = aggregate.Runs
					bucket.DistanceKM = aggregate.DistanceKM
				}
			}
		} else {
			workouts, listErr := allWorkouts(r.Context(), reader, firstStart.Format(time.RFC3339))
			if listErr != nil {
				writeReadError(w, listErr)
				return
			}
			for _, workout := range workouts {
				if !isRunning(workout.Type) {
					continue
				}
				start, parseErr := time.Parse(time.RFC3339Nano, workout.StartDate)
				if parseErr != nil || start.Before(firstStart) {
					continue
				}
				key := weekStart(start.In(location)).Format("2006-01-02")
				if bucket := byWeek[key]; bucket != nil {
					bucket.Runs++
					bucket.DistanceKM += distanceKM(workout.Distance, workout.DistanceUnit)
				}
			}
		}

		for i := range weeks {
			weeks[i] = *byWeek[weeks[i].StartDate]
			if i >= 3 {
				average := (weeks[i-3].DistanceKM + weeks[i-2].DistanceKM +
					weeks[i-1].DistanceKM + weeks[i].DistanceKM) / 4
				weeks[i].Average4WeekKM = &average
			}
		}

		current := byWeek[currentStart.Format("2006-01-02")]
		streak, streakIndex := 0, len(weeks)-1
		if current.Runs < runningStreakMinimum {
			streakIndex--
		}
		for i := streakIndex; i >= 0; i-- {
			if byWeek[weeks[i].StartDate].Runs < runningStreakMinimum {
				break
			}
			streak++
		}

		writeJSON(w, http.StatusOK, runningSummaryResponse{
			Timezone:             profile.Timezone,
			Unit:                 profile.DistanceUnit,
			WeeklyRunGoal:        profile.WeeklyRunGoal,
			WeeklyDistanceGoalKM: profile.WeeklyDistanceGoalKM,
			CurrentWeek:          *current,
			StreakWeeks:          streak,
			StreakMinimumRuns:    runningStreakMinimum,
			Weeks:                weeks,
		})
	}
}

func allWorkouts(ctx context.Context, reader Reader, from string) ([]storage.WorkoutSummary, error) {
	const pageSize = 100
	var all []storage.WorkoutSummary
	for offset := 0; ; offset += pageSize {
		items, page, err := reader.ListWorkouts(ctx, pageSize, offset, from, "")
		if err != nil {
			return nil, fmt.Errorf("list workouts for running summary: %w", err)
		}
		all = append(all, items...)
		if offset+pageSize >= int(page.Total) || len(items) == 0 {
			return all, nil
		}
	}
}

func weekStart(value time.Time) time.Time {
	midnight := time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
	daysSinceMonday := (int(midnight.Weekday()) + 6) % 7
	return midnight.AddDate(0, 0, -daysSinceMonday)
}

func isRunning(kind string) bool {
	normalized := strings.ToLower(strings.TrimSpace(kind))
	return normalized == "running" || strings.HasSuffix(normalized, "workoutactivitytyperunning")
}

func distanceKM(value *float64, unit string) float64 {
	if value == nil {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "m", "meter", "meters", "metre", "metres":
		return *value / 1000
	case "mi", "mile", "miles":
		return *value * 1.609344
	case "km", "kilometer", "kilometers", "kilometre", "kilometres":
		return *value
	default:
		return 0
	}
}
