package httpserver

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/shejby/hex/internal/readiness"
	"github.com/shejby/hex/internal/storage"
)

type RecoveryReader interface {
	GetRecoveryData(context.Context, int64, string, int) (storage.RecoveryData, error)
}

type recoveryResponse struct {
	readiness.Result
	LatestSleepHours   *float64             `json:"latest_sleep_hours,omitempty"`
	BaselineSleepHours *float64             `json:"baseline_sleep_hours,omitempty"`
	LatestHRV          *float64             `json:"latest_hrv,omitempty"`
	BaselineHRV        *float64             `json:"baseline_hrv,omitempty"`
	LatestRestingHR    *float64             `json:"latest_resting_heart_rate,omitempty"`
	BaselineRestingHR  *float64             `json:"baseline_resting_heart_rate,omitempty"`
	LoadRatio          *float64             `json:"training_load_ratio,omitempty"`
	UpdatedAt          string               `json:"updated_at,omitempty"`
	LatestSleep        *storage.SleepRecord `json:"latest_sleep,omitempty"`
}

func recoveryReadiness(reader Reader, profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		store, ok := reader.(RecoveryReader)
		if reader == nil || !ok || profiles == nil {
			writeError(w, http.StatusServiceUnavailable, "recovery data is unavailable")
			return
		}
		profile, err := profiles.GetProfile(r.Context())
		if err != nil {
			writeReadError(w, err)
			return
		}
		location, err := time.LoadLocation(profile.Timezone)
		if err != nil {
			location = time.UTC
		}
		data, err := store.GetRecoveryData(r.Context(), profile.ID, "", 365)
		if err != nil {
			writeReadError(w, err)
			return
		}

		sleepByDay := map[string]float64{}
		for _, item := range data.Sleep {
			started, err := time.Parse(time.RFC3339Nano, item.SessionStart)
			if err == nil && item.TotalSleepSeconds > 0 {
				day := started.In(location).Format("2006-01-02")
				sleepByDay[day] += item.TotalSleepSeconds / 3600
			}
		}
		metricDays := map[string]map[string]float64{}
		metricCounts := map[string]map[string]int{}
		for _, item := range data.Metrics {
			at, err := time.Parse(time.RFC3339Nano, item.Timestamp)
			if err != nil {
				continue
			}
			day := at.In(location).Format("2006-01-02")
			if metricDays[item.Name] == nil {
				metricDays[item.Name] = map[string]float64{}
				metricCounts[item.Name] = map[string]int{}
			}
			metricDays[item.Name][day] += item.Value
			metricCounts[item.Name][day]++
		}
		for name, days := range metricDays {
			for day, total := range days {
				days[day] = total / float64(metricCounts[name][day])
			}
		}
		allDays := map[string]bool{}
		for day := range sleepByDay {
			allDays[day] = true
		}
		for _, days := range metricDays {
			for day := range days {
				allDays[day] = true
			}
		}
		dates := make([]string, 0, len(allDays))
		for day := range allDays {
			dates = append(dates, day)
		}
		sort.Strings(dates)
		if len(dates) == 0 {
			writeJSON(w, http.StatusOK, recoveryResponse{Result: readiness.Calculate(readiness.Input{})})
			return
		}
		latestDay := dates[len(dates)-1]
		latestDate, _ := time.ParseInLocation("2006-01-02", latestDay, location)

		average := func(values map[string]float64) (*float64, *float64) {
			if len(values) == 0 {
				return nil, nil
			}
			keys := make([]string, 0, len(values))
			for day := range values {
				keys = append(keys, day)
			}
			sort.Strings(keys)
			currentDay := keys[len(keys)-1]
			current := values[currentDay]
			day, _ := time.ParseInLocation("2006-01-02", currentDay, location)
			start := day.AddDate(0, 0, -28)
			var sum float64
			var count int
			for date, value := range values {
				dateValue, err := time.ParseInLocation("2006-01-02", date, location)
				if err == nil && !dateValue.Before(start) && dateValue.Before(day) {
					sum += value
					count++
				}
			}
			currentValue := current
			var baseline *float64
			if count >= 7 {
				value := sum / float64(count)
				baseline = &value
			}
			return &currentValue, baseline
		}

		sleepNow, sleepBaseline := average(sleepByDay)
		hrvNow, hrvBaseline := average(metricDays["Heart Rate Variability"])
		rhrNow, rhrBaseline := average(metricDays["Resting Heart Rate"])

		// Compare the latest seven days of running distance with the preceding 28-day average week.
		loadRatio := 0.0
		inputLoadAvailable := false
		from := latestDate.AddDate(0, 0, -28).Format(time.RFC3339)
		to := latestDate.AddDate(0, 0, 1).Format(time.RFC3339)
		workouts, _, listErr := reader.ListWorkouts(r.Context(), 100, 0, from, to)
		if listErr == nil {
			var recent, prior float64
			for _, workout := range workouts {
				if !isRunning(workout.Type) {
					continue
				}
				started, err := time.Parse(time.RFC3339Nano, workout.StartDate)
				if err != nil {
					continue
				}
				km := distanceKM(workout.Distance, workout.DistanceUnit)
				if !started.In(location).Before(latestDate.AddDate(0, 0, -7)) {
					recent += km
				} else {
					prior += km
				}
			}
			if prior > 0 {
				loadRatio = recent / (prior / 4)
				inputLoadAvailable = true
			}
		}

		input := readiness.Input{LoadRatio: loadRatio, LoadAvailable: inputLoadAvailable}
		if sleepNow != nil {
			input.SleepHours = *sleepNow
		}
		if sleepBaseline != nil {
			input.BaselineSleepHours = *sleepBaseline
		}
		if hrvNow != nil {
			input.HRV = *hrvNow
		}
		if hrvBaseline != nil {
			input.BaselineHRV = *hrvBaseline
		}
		if rhrNow != nil {
			input.RestingHR = *rhrNow
		}
		if rhrBaseline != nil {
			input.BaselineRestingHR = *rhrBaseline
		}
		var latestSleep *storage.SleepRecord
		if len(data.Sleep) > 0 {
			latestSleep = &data.Sleep[0]
		}
		response := recoveryResponse{
			Result: readiness.Calculate(input), LatestSleepHours: sleepNow, BaselineSleepHours: sleepBaseline,
			LatestHRV: hrvNow, BaselineHRV: hrvBaseline, LatestRestingHR: rhrNow,
			BaselineRestingHR: rhrBaseline, UpdatedAt: latestDay, LatestSleep: latestSleep,
		}
		if inputLoadAvailable {
			response.LoadRatio = &loadRatio
		}
		writeJSON(w, http.StatusOK, response)
	}
}
