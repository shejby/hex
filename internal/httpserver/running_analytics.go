package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"time"
)

type runningPeriod struct {
	Period      string  `json:"period"`
	Runs        int     `json:"runs"`
	DistanceKM  float64 `json:"distance_km"`
	ActiveWeeks int     `json:"active_weeks"`
	GoalWeeks   int     `json:"goal_weeks"`
}

type runningAnalyticsResponse struct {
	Timezone string          `json:"timezone"`
	Years    []runningPeriod `json:"years"`
	Months   []runningPeriod `json:"months"`
}

type runningBucket struct {
	runs       int
	distanceKM float64
	weeks      map[string]int
}

func runningAnalytics(reader Reader, profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if reader == nil || profiles == nil {
			writeError(w, http.StatusServiceUnavailable, "running analytics storage is unavailable")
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
		cache, cacheEnabled := reader.(interface {
			GetRunningAnalyticsCache(context.Context, string) ([]byte, bool, error)
			SetRunningAnalyticsCache(context.Context, string, []byte) error
		})
		if cacheEnabled {
			if payload, found, cacheErr := cache.GetRunningAnalyticsCache(r.Context(), profile.Timezone); cacheErr == nil && found {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(payload)
				return
			}
		}
		workouts, err := allWorkouts(r.Context(), reader, "")
		if err != nil {
			writeReadError(w, err)
			return
		}

		years := make(map[string]*runningBucket)
		months := make(map[string]*runningBucket)
		for _, workout := range workouts {
			if !isRunning(workout.Type) {
				continue
			}
			start, parseErr := time.Parse(time.RFC3339Nano, workout.StartDate)
			if parseErr != nil {
				continue
			}
			local := start.In(location)
			yearKey, monthKey := local.Format("2006"), local.Format("2006-01")
			if years[yearKey] == nil {
				years[yearKey] = &runningBucket{weeks: make(map[string]int)}
			}
			if months[monthKey] == nil {
				months[monthKey] = &runningBucket{weeks: make(map[string]int)}
			}
			weekKey := weekStart(local).Format("2006-01-02")
			distance := distanceKM(workout.Distance, workout.DistanceUnit)
			for _, bucket := range []*runningBucket{years[yearKey], months[monthKey]} {
				bucket.runs++
				bucket.distanceKM += distance
				bucket.weeks[weekKey]++
			}
		}

		yearKeys := make([]string, 0, len(years))
		for key := range years {
			yearKeys = append(yearKeys, key)
		}
		sort.Strings(yearKeys)
		yearPeriods := make([]runningPeriod, 0, len(yearKeys))
		for _, key := range yearKeys {
			yearPeriods = append(yearPeriods, summarizeRunningBucket(key, years[key]))
		}

		now := time.Now().In(location)
		firstMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, location).AddDate(0, -23, 0)
		monthPeriods := make([]runningPeriod, 0, 24)
		for i := 0; i < 24; i++ {
			key := firstMonth.AddDate(0, i, 0).Format("2006-01")
			bucket := months[key]
			if bucket == nil {
				bucket = &runningBucket{weeks: make(map[string]int)}
			}
			monthPeriods = append(monthPeriods, summarizeRunningBucket(key, bucket))
		}

		response := runningAnalyticsResponse{
			Timezone: profile.Timezone,
			Years:    yearPeriods,
			Months:   monthPeriods,
		}
		if cacheEnabled {
			if payload, marshalErr := json.Marshal(response); marshalErr == nil {
				_ = cache.SetRunningAnalyticsCache(r.Context(), profile.Timezone, payload)
			}
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func summarizeRunningBucket(period string, bucket *runningBucket) runningPeriod {
	result := runningPeriod{Period: period, Runs: bucket.runs, DistanceKM: bucket.distanceKM}
	for _, runs := range bucket.weeks {
		if runs > 0 {
			result.ActiveWeeks++
		}
		if runs >= runningStreakMinimum {
			result.GoalWeeks++
		}
	}
	return result
}
