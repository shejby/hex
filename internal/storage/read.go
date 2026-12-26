package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
	if from != "" {
		if _, err := time.Parse(time.RFC3339Nano, from); err != nil {
			return nil, Page{}, fmt.Errorf("%w: from must be an RFC 3339 timestamp", ErrInvalidFilter)
		}
	}
	if to != "" {
		if _, err := time.Parse(time.RFC3339Nano, to); err != nil {
			return nil, Page{}, fmt.Errorf("%w: to must be an RFC 3339 timestamp", ErrInvalidFilter)
		}
	}
	if from != "" && to != "" {
		start, _ := time.Parse(time.RFC3339Nano, from)
		end, _ := time.Parse(time.RFC3339Nano, to)
		if end.Before(start) {
			return nil, Page{}, fmt.Errorf("%w: to must not be before from", ErrInvalidFilter)
		}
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
		COALESCE(json_extract(payload_json, '$.energy_unit'), ''),
		COALESCE(json_extract(payload_json, '$.source.name'), '')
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
			&item.DisplayName, &distance, &item.DistanceUnit, &duration, &energy, &item.EnergyUnit, &item.SourceName); err != nil {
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

func validatePage(limit, offset int) error {
	if limit < 1 || limit > 100 {
		return errors.New("limit must be between 1 and 100")
	}
	if offset < 0 || offset > 1000000 {
		return errors.New("offset must be between 0 and 1000000")
	}
	return nil
}
