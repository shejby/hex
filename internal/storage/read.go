package storage

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/shejby/hex/internal/healthimport"
)

type ImportRecord struct {
	ID           int64  `json:"id"`
	SHA256       string `json:"sha256"`
	ExportDate   string `json:"export_date"`
	RangeStart   string `json:"range_start"`
	RangeEnd     string `json:"range_end"`
	WorkoutCount int    `json:"workout_count"`
	ImportedAt   string `json:"imported_at"`
}

type WorkoutSummary struct {
	ID           int64    `json:"id"`
	SourceName   string   `json:"source_name,omitempty"`
	SourceID     string   `json:"source_workout_id"`
	Type         string   `json:"type"`
	DisplayName  string   `json:"display_name,omitempty"`
	StartDate    string   `json:"start_date"`
	EndDate      string   `json:"end_date"`
	Distance     *float64 `json:"distance,omitempty"`
	DistanceUnit string   `json:"distance_unit,omitempty"`
	Duration     *float64 `json:"duration,omitempty"`
	Energy       *float64 `json:"energy,omitempty"`
	EnergyUnit   string   `json:"energy_unit,omitempty"`
}

type WorkoutDetail struct {
	WorkoutSummary
	FirstImportID int64                `json:"first_import_id"`
	Workout       healthimport.Workout `json:"workout"`
}

type Page struct {
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
	Total  int64 `json:"total"`
}

func (s *Store) ListImports(ctx context.Context, limit, offset int) ([]ImportRecord, Page, error) {
	if err := validatePage(limit, offset); err != nil {
		return nil, Page{}, err
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM imports").Scan(&total); err != nil {
		return nil, Page{}, fmt.Errorf("count imports: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, sha256, export_date, range_start, range_end, workout_count, imported_at
		FROM imports ORDER BY imported_at DESC, id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, Page{}, fmt.Errorf("list imports: %w", err)
	}
	defer rows.Close()

	items := make([]ImportRecord, 0)
	for rows.Next() {
		var item ImportRecord
		if err := rows.Scan(&item.ID, &item.SHA256, &item.ExportDate, &item.RangeStart, &item.RangeEnd, &item.WorkoutCount, &item.ImportedAt); err != nil {
			return nil, Page{}, fmt.Errorf("scan import: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, Page{}, fmt.Errorf("iterate imports: %w", err)
	}
	return items, Page{Limit: limit, Offset: offset, Total: total}, nil
}

func (s *Store) ListWorkouts(ctx context.Context, limit, offset int, from, to string) ([]WorkoutSummary, Page, error) {
	if err := validatePage(limit, offset); err != nil {
		return nil, Page{}, err
	}
	if err := ValidateWorkoutDateRange(from, to); err != nil {
		return nil, Page{}, err
	}

	where := " WHERE (? = '' OR julianday(start_date) >= julianday(?)) AND (? = '' OR julianday(start_date) <= julianday(?))"
	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM workouts"+where, from, from, to, to).Scan(&total); err != nil {
		return nil, Page{}, fmt.Errorf("count workouts: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, source_name, source_workout_id, workout_type, start_date, end_date,
		COALESCE(json_extract(payload_json, '$.display_name'), ''),
		json_extract(payload_json, '$.distance'),
		COALESCE(json_extract(payload_json, '$.distance_unit'), ''),
		json_extract(payload_json, '$.duration'),
		json_extract(payload_json, '$.energy'),
		COALESCE(json_extract(payload_json, '$.energy_unit'), '')
		FROM workouts`+where+` ORDER BY julianday(start_date) DESC, id DESC LIMIT ? OFFSET ?`, from, from, to, to, limit, offset)
	if err != nil {
		return nil, Page{}, fmt.Errorf("list workouts: %w", err)
	}
	defer rows.Close()

	items := make([]WorkoutSummary, 0)
	for rows.Next() {
		var item WorkoutSummary
		var distance, duration, energy sql.NullFloat64
		if err := rows.Scan(&item.ID, &item.SourceName, &item.SourceID, &item.Type, &item.StartDate, &item.EndDate,
			&item.DisplayName, &distance, &item.DistanceUnit, &duration, &energy, &item.EnergyUnit); err != nil {
			return nil, Page{}, fmt.Errorf("scan workout: %w", err)
		}
		if distance.Valid {
			item.Distance = &distance.Float64
		}
		if duration.Valid {
			item.Duration = &duration.Float64
		}
		if energy.Valid {
			item.Energy = &energy.Float64
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, Page{}, fmt.Errorf("iterate workouts: %w", err)
	}
	return items, Page{Limit: limit, Offset: offset, Total: total}, nil
}

// ValidateWorkoutDateRange validates the optional inclusive workout start-date filters.
func ValidateWorkoutDateRange(from, to string) error {
	if from != "" {
		if _, err := time.Parse(time.RFC3339Nano, from); err != nil {
			return fmt.Errorf("%w: from must be an RFC 3339 timestamp", ErrInvalidFilter)
		}
	}
	if to != "" {
		if _, err := time.Parse(time.RFC3339Nano, to); err != nil {
			return fmt.Errorf("%w: to must be an RFC 3339 timestamp", ErrInvalidFilter)
		}
	}
	if from != "" && to != "" {
		start, _ := time.Parse(time.RFC3339Nano, from)
		end, _ := time.Parse(time.RFC3339Nano, to)
		if end.Before(start) {
			return fmt.Errorf("%w: to must not be before from", ErrInvalidFilter)
		}
	}
	return nil
}

// WriteWorkoutsCSV streams a stable, portable summary of workouts in chronological order.
// GPS routes and per-sample health measurements are intentionally excluded.
func (s *Store) WriteWorkoutsCSV(ctx context.Context, dst io.Writer, from, to string) (int64, error) {
	if err := ValidateWorkoutDateRange(from, to); err != nil {
		return 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT source_name, source_workout_id, workout_type,
		COALESCE(json_extract(payload_json, '$.display_name'), ''), start_date, end_date,
		json_extract(payload_json, '$.distance'),
		COALESCE(json_extract(payload_json, '$.distance_unit'), ''),
		json_extract(payload_json, '$.duration'),
		json_extract(payload_json, '$.energy'),
		COALESCE(json_extract(payload_json, '$.energy_unit'), '')
		FROM workouts
		WHERE (? = '' OR julianday(start_date) >= julianday(?))
			AND (? = '' OR julianday(start_date) <= julianday(?))
		ORDER BY julianday(start_date) ASC, id ASC`, from, from, to, to)
	if err != nil {
		return 0, fmt.Errorf("query workouts for CSV export: %w", err)
	}
	defer rows.Close()

	writer := csv.NewWriter(dst)
	if err := writer.Write([]string{"source_name", "source_workout_id", "activity_type", "display_name", "start_date", "end_date", "distance", "distance_unit", "duration_seconds", "energy", "energy_unit"}); err != nil {
		return 0, fmt.Errorf("write CSV header: %w", err)
	}
	var count int64
	for rows.Next() {
		var sourceName, sourceID, activityType, displayName, startDate, endDate, distanceUnit, energyUnit string
		var distance, duration, energy sql.NullFloat64
		if err := rows.Scan(&sourceName, &sourceID, &activityType, &displayName, &startDate, &endDate,
			&distance, &distanceUnit, &duration, &energy, &energyUnit); err != nil {
			return count, fmt.Errorf("scan workout for CSV export: %w", err)
		}
		record := []string{
			csvText(sourceName), csvText(sourceID), csvText(activityType), csvText(displayName),
			startDate, endDate, csvNumber(distance), distanceUnit, csvNumber(duration),
			csvNumber(energy), energyUnit,
		}
		if err := writer.Write(record); err != nil {
			return count, fmt.Errorf("write workout CSV row: %w", err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return count, fmt.Errorf("iterate workouts for CSV export: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return count, fmt.Errorf("flush workout CSV: %w", err)
	}
	return count, nil
}

func csvNumber(value sql.NullFloat64) string {
	if !value.Valid {
		return ""
	}
	return strconv.FormatFloat(value.Float64, 'f', -1, 64)
}

// csvText prevents spreadsheet applications from interpreting imported text as formulas.
func csvText(value string) string {
	trimmed := strings.TrimLeft(value, " 	\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}

func (s *Store) GetWorkout(ctx context.Context, id int64) (WorkoutDetail, error) {
	var detail WorkoutDetail
	var payload string
	err := s.db.QueryRowContext(ctx, `SELECT id, source_name, source_workout_id, workout_type, start_date, end_date, payload_json, first_import_id
		FROM workouts WHERE id = ?`, id).Scan(&detail.ID, &detail.SourceName, &detail.SourceID, &detail.Type, &detail.StartDate, &detail.EndDate, &payload, &detail.FirstImportID)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkoutDetail{}, ErrNotFound
	}
	if err != nil {
		return WorkoutDetail{}, fmt.Errorf("get workout: %w", err)
	}
	if err := json.Unmarshal([]byte(payload), &detail.Workout); err != nil {
		return WorkoutDetail{}, fmt.Errorf("decode stored workout: %w", err)
	}
	detail.DisplayName, detail.Distance, detail.DistanceUnit = detail.Workout.DisplayName, detail.Workout.Distance, detail.Workout.DistanceUnit
	detail.Duration, detail.Energy, detail.EnergyUnit = detail.Workout.Duration, detail.Workout.Energy, detail.Workout.EnergyUnit
	return detail, nil
}

type RunningRecords struct {
	TotalRuns              int
	LongestDistanceKM      *float64
	LongestDistanceDate    string
	FastestPaceSecondsKM   *float64
	FastestPaceDate        string
	LongestDurationSeconds *float64
	LongestDurationDate    string
}

// RunningRecords aggregates all-time running records in SQLite without paging
// every workout into the application.
func (s *Store) RunningRecords(ctx context.Context) (RunningRecords, error) {
	const query = `WITH running AS (
		SELECT start_date,
			CASE lower(trim(COALESCE(json_extract(payload_json, '$.distance_unit'), '')))
				WHEN 'm' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) / 1000.0
				WHEN 'meter' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) / 1000.0
				WHEN 'meters' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) / 1000.0
				WHEN 'metre' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) / 1000.0
				WHEN 'metres' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) / 1000.0
				WHEN 'mi' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) * 1.609344
				WHEN 'mile' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) * 1.609344
				WHEN 'miles' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) * 1.609344
				WHEN 'km' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
				WHEN 'kilometer' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
				WHEN 'kilometers' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
				WHEN 'kilometre' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
				WHEN 'kilometres' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
				ELSE 0 END AS distance_km,
			CAST(json_extract(payload_json, '$.duration') AS REAL) AS duration
		FROM workouts
		WHERE lower(trim(workout_type)) = 'running'
			OR lower(trim(workout_type)) LIKE '%workoutactivitytyperunning'
	)
	SELECT
		(SELECT COUNT(*) FROM running),
		(SELECT distance_km FROM running WHERE distance_km > 0 ORDER BY distance_km DESC, start_date ASC LIMIT 1),
		(SELECT start_date FROM running WHERE distance_km > 0 ORDER BY distance_km DESC, start_date ASC LIMIT 1),
		(SELECT duration / distance_km FROM running WHERE distance_km > 0 AND duration > 0 ORDER BY duration / distance_km ASC LIMIT 1),
		(SELECT start_date FROM running WHERE distance_km > 0 AND duration > 0 ORDER BY duration / distance_km ASC LIMIT 1),
		(SELECT duration FROM running WHERE duration > 0 ORDER BY duration DESC, start_date ASC LIMIT 1),
		(SELECT start_date FROM running WHERE duration > 0 ORDER BY duration DESC, start_date ASC LIMIT 1)`
	var result RunningRecords
	var longestDistance, fastestPace, longestDuration sql.NullFloat64
	var longestDate, fastestDate, durationDate sql.NullString
	err := s.db.QueryRowContext(ctx, query).Scan(&result.TotalRuns, &longestDistance, &longestDate, &fastestPace, &fastestDate, &longestDuration, &durationDate)
	if err != nil {
		return RunningRecords{}, fmt.Errorf("aggregate running records: %w", err)
	}
	if longestDistance.Valid {
		result.LongestDistanceKM = &longestDistance.Float64
	}
	if longestDate.Valid {
		result.LongestDistanceDate = longestDate.String
	}
	if fastestPace.Valid {
		result.FastestPaceSecondsKM = &fastestPace.Float64
	}
	if fastestDate.Valid {
		result.FastestPaceDate = fastestDate.String
	}
	if longestDuration.Valid {
		result.LongestDurationSeconds = &longestDuration.Float64
	}
	if durationDate.Valid {
		result.LongestDurationDate = durationDate.String
	}
	return result, nil
}

func (s *Store) GetRunningAnalyticsCache(ctx context.Context, timezone string) ([]byte, bool, error) {
	var payload string
	err := s.db.QueryRowContext(ctx, "SELECT payload_json FROM running_analytics_cache WHERE id = 1 AND timezone = ?", timezone).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read running analytics cache: %w", err)
	}
	return []byte(payload), true, nil
}

func (s *Store) SetRunningAnalyticsCache(ctx context.Context, timezone string, payload []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO running_analytics_cache(id, timezone, payload_json, updated_at)
		VALUES(1, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET timezone = excluded.timezone,
			payload_json = excluded.payload_json, updated_at = excluded.updated_at`,
		timezone, string(payload), time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("write running analytics cache: %w", err)
	}
	return nil
}

type RunningWeekRange struct {
	Key   string
	Start string
	End   string
}

type RunningWeekAggregate struct {
	Key        string
	Runs       int
	DistanceKM float64
}

// AggregateRunningWeeks performs the recent running rollup in SQLite. The
// caller supplies timezone-aware week boundaries so DST and profile timezone
// rules remain handled by Go's IANA timezone database.
func (s *Store) AggregateRunningWeeks(ctx context.Context, ranges []RunningWeekRange) ([]RunningWeekAggregate, error) {
	if len(ranges) == 0 {
		return []RunningWeekAggregate{}, nil
	}
	var query strings.Builder
	query.WriteString("WITH running AS (SELECT start_date, CASE lower(trim(COALESCE(json_extract(payload_json, '$.distance_unit'), '')))")
	units := map[string]string{
		"m": "/ 1000.0", "meter": "/ 1000.0", "meters": "/ 1000.0", "metre": "/ 1000.0", "metres": "/ 1000.0",
		"mi": "* 1.609344", "mile": "* 1.609344", "miles": "* 1.609344",
		"km": "", "kilometer": "", "kilometers": "", "kilometre": "", "kilometres": "",
	}
	for unit, conversion := range units {
		query.WriteString(" WHEN '" + unit + "' THEN CAST(json_extract(payload_json, '$.distance') AS REAL) " + conversion)
	}
	query.WriteString(" ELSE 0 END AS distance_km FROM workouts WHERE lower(trim(workout_type)) = 'running' OR lower(trim(workout_type)) LIKE '%workoutactivitytyperunning'), buckets AS (SELECT CASE")
	args := make([]any, 0, len(ranges)*3+2)
	for _, item := range ranges {
		query.WriteString(" WHEN julianday(start_date) >= julianday(?) AND julianday(start_date) < julianday(?) THEN ?")
		args = append(args, item.Start, item.End, item.Key)
	}
	query.WriteString(" ELSE '' END AS week_key, distance_km FROM running WHERE julianday(start_date) >= julianday(?) AND julianday(start_date) < julianday(?)) SELECT week_key, COUNT(*), COALESCE(SUM(distance_km), 0) FROM buckets WHERE week_key <> '' GROUP BY week_key")
	args = append(args, ranges[0].Start, ranges[len(ranges)-1].End)
	rows, err := s.db.QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("aggregate running weeks: %w", err)
	}
	defer rows.Close()
	result := make([]RunningWeekAggregate, 0, len(ranges))
	for rows.Next() {
		var item RunningWeekAggregate
		if err := rows.Scan(&item.Key, &item.Runs, &item.DistanceKM); err != nil {
			return nil, fmt.Errorf("scan running week aggregate: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate running week aggregates: %w", err)
	}
	return result, nil
}

type RunningActivity struct {
	StartDate  string
	DistanceKM float64
}

// RunningProgress reads a bounded recent window and uses SQL lookups for the latest run and latest configured long run.
func (s *Store) RunningProgress(ctx context.Context, from, to string, longRunGoalKM float64) ([]RunningActivity, string, *RunningActivity, error) {
	const expr = `COALESCE(CASE lower(trim(COALESCE(json_extract(payload_json, '$.distance_unit'), '')))
		WHEN 'm' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)/1000.0
		WHEN 'meter' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)/1000.0
		WHEN 'meters' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)/1000.0
		WHEN 'metre' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)/1000.0
		WHEN 'metres' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)/1000.0
		WHEN 'mi' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)*1.609344
		WHEN 'mile' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)*1.609344
		WHEN 'miles' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)*1.609344
		WHEN 'km' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
		WHEN 'kilometer' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
		WHEN 'kilometers' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
		WHEN 'kilometre' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
		WHEN 'kilometres' THEN CAST(json_extract(payload_json, '$.distance') AS REAL)
		ELSE 0 END, 0)`
	query := `SELECT start_date, ` + expr + ` FROM workouts
		WHERE (lower(trim(workout_type))='running' OR lower(trim(workout_type)) LIKE '%workoutactivitytyperunning')
		AND julianday(start_date)>=julianday(?) AND julianday(start_date)<julianday(?)
		ORDER BY julianday(start_date)`
	rows, err := s.db.QueryContext(ctx, query, from, to)
	if err != nil {
		return nil, "", nil, fmt.Errorf("query recent running activity: %w", err)
	}
	defer rows.Close()
	activities := make([]RunningActivity, 0)
	for rows.Next() {
		var activity RunningActivity
		if err := rows.Scan(&activity.StartDate, &activity.DistanceKM); err != nil {
			return nil, "", nil, fmt.Errorf("scan recent running activity: %w", err)
		}
		activities = append(activities, activity)
	}
	if err := rows.Err(); err != nil {
		return nil, "", nil, fmt.Errorf("iterate recent running activity: %w", err)
	}

	var lastRun sql.NullString
	err = s.db.QueryRowContext(ctx, `SELECT start_date FROM workouts
		WHERE lower(trim(workout_type))='running' OR lower(trim(workout_type)) LIKE '%workoutactivitytyperunning'
		ORDER BY julianday(start_date) DESC LIMIT 1`).Scan(&lastRun)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil, fmt.Errorf("find latest running activity: %w", err)
	}

	var latestLong *RunningActivity
	if longRunGoalKM > 0 {
		var activity RunningActivity
		longRunQuery := `SELECT start_date, ` + expr + ` FROM workouts
			WHERE (lower(trim(workout_type))='running' OR lower(trim(workout_type)) LIKE '%workoutactivitytyperunning')
			AND ` + expr + ` >= ? ORDER BY julianday(start_date) DESC LIMIT 1`
		if err := s.db.QueryRowContext(ctx, longRunQuery, longRunGoalKM).Scan(&activity.StartDate, &activity.DistanceKM); err == nil {
			latestLong = &activity
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, "", nil, fmt.Errorf("find latest long run: %w", err)
		}
	}
	last := ""
	if lastRun.Valid {
		last = lastRun.String
	}
	return activities, last, latestLong, nil
}

type RunningRoute struct {
	WorkoutID int64
	StartDate string
	RouteJSON []byte
}

// ListRunningRoutes reads only the route payload for running workouts. It
// deliberately avoids decoding unrelated heart-rate and metric histories.
func (s *Store) ListRunningRoutes(ctx context.Context) ([]RunningRoute, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, start_date, json_extract(payload_json, '$.route')
		FROM workouts
		WHERE (lower(trim(workout_type)) = 'running'
			OR lower(trim(workout_type)) LIKE '%workoutactivitytyperunning')
			AND json_type(payload_json, '$.route') = 'array'
		ORDER BY start_date ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list running routes: %w", err)
	}
	defer rows.Close()
	routes := make([]RunningRoute, 0)
	for rows.Next() {
		var item RunningRoute
		var route sql.NullString
		if err := rows.Scan(&item.WorkoutID, &item.StartDate, &route); err != nil {
			return nil, fmt.Errorf("scan running route: %w", err)
		}
		if route.Valid && route.String != "" && route.String != "[]" {
			item.RouteJSON = []byte(route.String)
			routes = append(routes, item)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate running routes: %w", err)
	}
	return routes, nil
}

func (s *Store) GetRunningEffortsCache(ctx context.Context) ([]byte, bool, error) {
	var payload string
	err := s.db.QueryRowContext(ctx, "SELECT payload_json FROM running_efforts_cache WHERE id = 1 AND algorithm_version = 3").Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read running efforts cache: %w", err)
	}
	return []byte(payload), true, nil
}

func (s *Store) SetRunningEffortsCache(ctx context.Context, payload []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO running_efforts_cache(id, payload_json, updated_at, algorithm_version)
		VALUES(1, ?, ?, 3)
		ON CONFLICT(id) DO UPDATE SET payload_json = excluded.payload_json,
			updated_at = excluded.updated_at, algorithm_version = excluded.algorithm_version`,
		string(payload), time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("write running efforts cache: %w", err)
	}
	return nil
}

func validatePage(limit, offset int) error {
	if limit < 1 || limit > 100 {
		return errors.New("limit must be between 1 and 100")
	}
	if offset < 0 || offset > 1000000 {
		return errors.New("offset must be between 0 and 1000000")
	}
	return nil
}
