package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shejby/hex/internal/storage"
)

const (
	runningStreakMinimum = 2
	runningSummaryWeeks  = 16
	runningProgressWeeks = 8
)

type runningWeek struct {
	StartDate      string   `json:"start_date"`
	Runs           int      `json:"runs"`
	DistanceKM     float64  `json:"distance_km"`
	Average4WeekKM *float64 `json:"average_4_week_km,omitempty"`
	Average8WeekKM *float64 `json:"average_8_week_km,omitempty"`
}

type runningWindow struct {
	Runs       int     `json:"runs"`
	DistanceKM float64 `json:"distance_km"`
}

type runningSummaryResponse struct {
	Timezone             string        `json:"timezone"`
	Unit                 string        `json:"unit"`
	WeeklyRunGoal        int           `json:"weekly_run_goal"`
	WeeklyDistanceGoalKM float64       `json:"weekly_distance_goal_km"`
	LongRunGoalKM        float64       `json:"long_run_goal_km"`
	AnnualDistanceKM     float64       `json:"annual_distance_km"`
	AnnualDistanceGoalKM float64       `json:"annual_distance_goal_km"`
	AnnualMilestoneKM    float64       `json:"annual_milestone_km"`
	Year                 string        `json:"year"`
	CurrentWeek          runningWeek   `json:"current_week"`
	StreakWeeks          int           `json:"streak_weeks"`
	StreakMinimumRuns    int           `json:"streak_minimum_runs"`
	Weeks                []runningWeek `json:"weeks"`
	LongestRunThisWeekKM float64       `json:"longest_run_this_week_km"`
	LongestRun8WeeksKM   float64       `json:"longest_run_8_weeks_km"`
	LongestRun8WeeksDate string        `json:"longest_run_8_weeks_date,omitempty"`
	LatestLongRunKM      *float64      `json:"latest_long_run_km,omitempty"`
	LatestLongRunDate    string        `json:"latest_long_run_date,omitempty"`
	Last7Days            runningWindow `json:"last_7_days"`
	Last28Days           runningWindow `json:"last_28_days"`
	DaysSinceLastRun     *int          `json:"days_since_last_run,omitempty"`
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

		now := time.Now().In(location)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
		currentStart := weekStart(now)
		firstStart := currentStart.AddDate(0, 0, -7*(runningSummaryWeeks-1))
		progressStart := currentStart.AddDate(0, 0, -7*(runningProgressWeeks-1))
		yearStart := time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, location)
		nextYearStart := yearStart.AddDate(1, 0, 0)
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
				Key: key, Start: start.Format(time.RFC3339), End: end.Format(time.RFC3339),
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
					bucket.Runs, bucket.DistanceKM = aggregate.Runs, aggregate.DistanceKM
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
			if i >= 7 {
				var total float64
				for j := i - 7; j <= i; j++ {
					total += weeks[j].DistanceKM
				}
				average := total / 8
				weeks[i].Average8WeekKM = &average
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

		activities, lastRun, latestLongRun, err := runningProgressData(
			r.Context(), reader, progressStart, today.AddDate(0, 0, 1), profile.LongRunGoalKM,
		)
		if err != nil {
			writeReadError(w, err)
			return
		}
		annualDistanceKM, annualErr := runningYearDistance(r.Context(), reader, yearStart, nextYearStart)
		if annualErr != nil {
			writeReadError(w, annualErr)
			return
		}
		result := runningSummaryResponse{
			Year: strconv.Itoa(now.Year()), AnnualDistanceKM: annualDistanceKM,
			AnnualDistanceGoalKM: profile.AnnualDistanceGoalKM, AnnualMilestoneKM: profile.AnnualMilestoneKM,
			Timezone: profile.Timezone, Unit: profile.DistanceUnit,
			WeeklyRunGoal: profile.WeeklyRunGoal, WeeklyDistanceGoalKM: profile.WeeklyDistanceGoalKM,
			LongRunGoalKM: profile.LongRunGoalKM, CurrentWeek: *current, StreakWeeks: streak,
			StreakMinimumRuns: runningStreakMinimum, Weeks: weeks,
		}
		sevenStart := today.AddDate(0, 0, -6)
		twentyEightStart := today.AddDate(0, 0, -27)
		for _, activity := range activities {
			start, parseErr := time.Parse(time.RFC3339Nano, activity.StartDate)
			if parseErr != nil {
				continue
			}
			localStart := start.In(location)
			if !localStart.Before(currentStart) && localStart.Before(today.AddDate(0, 0, 1)) &&
				activity.DistanceKM > result.LongestRunThisWeekKM {
				result.LongestRunThisWeekKM = activity.DistanceKM
			}
			if !localStart.Before(progressStart) && activity.DistanceKM > result.LongestRun8WeeksKM {
				result.LongestRun8WeeksKM = activity.DistanceKM
				result.LongestRun8WeeksDate = localStart.Format("2006-01-02")
			}
			if !localStart.Before(sevenStart) && localStart.Before(today.AddDate(0, 0, 1)) {
				result.Last7Days.Runs++
				result.Last7Days.DistanceKM += activity.DistanceKM
			}
			if !localStart.Before(twentyEightStart) && localStart.Before(today.AddDate(0, 0, 1)) {
				result.Last28Days.Runs++
				result.Last28Days.DistanceKM += activity.DistanceKM
			}
		}
		if latestLongRun != nil {
			result.LatestLongRunKM = &latestLongRun.DistanceKM
			result.LatestLongRunDate = latestLongRun.StartDate
		}
		if lastRun != "" {
			if last, parseErr := time.Parse(time.RFC3339Nano, lastRun); parseErr == nil {
				local := last.In(location)
				lastDate := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
				todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
				days := int(todayDate.Sub(lastDate).Hours() / 24)
				if days < 0 {
					days = 0
				}
				result.DaysSinceLastRun = &days
			}
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func runningProgressData(ctx context.Context, reader Reader, from, to time.Time, longRunGoalKM float64) ([]storage.RunningActivity, string, *storage.RunningActivity, error) {
	if source, ok := reader.(interface {
		RunningProgress(context.Context, string, string, float64) ([]storage.RunningActivity, string, *storage.RunningActivity, error)
	}); ok {
		return source.RunningProgress(ctx, from.Format(time.RFC3339), to.Format(time.RFC3339), longRunGoalKM)
	}
	workouts, err := allWorkouts(ctx, reader, "")
	if err != nil {
		return nil, "", nil, err
	}
	activities := make([]storage.RunningActivity, 0)
	lastRun := ""
	var latestLong *storage.RunningActivity
	for _, workout := range workouts {
		if !isRunning(workout.Type) {
			continue
		}
		if lastRun == "" || workout.StartDate > lastRun {
			lastRun = workout.StartDate
		}
		start, parseErr := time.Parse(time.RFC3339Nano, workout.StartDate)
		if parseErr != nil {
			continue
		}
		distance := distanceKM(workout.Distance, workout.DistanceUnit)
		if !start.Before(from) && start.Before(to) {
			activities = append(activities, storage.RunningActivity{StartDate: workout.StartDate, DistanceKM: distance})
		}
		if longRunGoalKM > 0 && distance >= longRunGoalKM && (latestLong == nil || workout.StartDate > latestLong.StartDate) {
			latestLong = &storage.RunningActivity{StartDate: workout.StartDate, DistanceKM: distance}
		}
	}
	return activities, lastRun, latestLong, nil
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

func runningYearDistance(ctx context.Context, reader Reader, from, to time.Time) (float64, error) {
	if aggregateReader, ok := reader.(interface {
		AggregateRunningWeeks(context.Context, []storage.RunningWeekRange) ([]storage.RunningWeekAggregate, error)
	}); ok {
		items, err := aggregateReader.AggregateRunningWeeks(ctx, []storage.RunningWeekRange{{
			Key: from.Format("2006"), Start: from.Format(time.RFC3339), End: to.Format(time.RFC3339),
		}})
		if err != nil {
			return 0, fmt.Errorf("aggregate current-year running distance: %w", err)
		}
		if len(items) == 0 {
			return 0, nil
		}
		return items[0].DistanceKM, nil
	}
	workouts, err := allWorkouts(ctx, reader, from.Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	var total float64
	for _, workout := range workouts {
		if isRunning(workout.Type) {
			total += distanceKM(workout.Distance, workout.DistanceUnit)
		}
	}
	return total, nil
}
