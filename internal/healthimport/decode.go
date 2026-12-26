package healthimport

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

var (
	ErrTooLarge          = errors.New("health export exceeds size limit")
	ErrInvalidJSON       = errors.New("invalid health export JSON")
	ErrUnsupportedFormat = errors.New("unsupported health export format")
	ErrInvalidDocument  = errors.New("invalid health export document")
)

type DateRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Days  *int   `json:"days,omitempty"`
}

type Source struct {
	Name             string `json:"name,omitempty"`
	Device           string `json:"device,omitempty"`
	BundleIdentifier string `json:"bundle_identifier,omitempty"`
}

type Workout struct {
	ID             string          `json:"id"`
	Type           string          `json:"type"`
	DisplayName    string          `json:"display_name,omitempty"`
	StartDate      string          `json:"start_date"`
	EndDate        string          `json:"end_date"`
	Distance       *float64        `json:"distance,omitempty"`
	DistanceUnit   string          `json:"distance_unit,omitempty"`
	Duration       *float64        `json:"duration,omitempty"`
	Energy         *float64        `json:"energy,omitempty"`
	EnergyUnit     string          `json:"energy_unit,omitempty"`
	Source         Source          `json:"source,omitempty"`
	ReportedTotals json.RawMessage `json:"reported_totals,omitempty"`
	DerivedTotals  json.RawMessage `json:"derived_totals,omitempty"`
	HeartRate      json.RawMessage `json:"heart_rate,omitempty"`
	Metrics        json.RawMessage `json:"metrics,omitempty"`
	Events         json.RawMessage `json:"events,omitempty"`
	Route          json.RawMessage `json:"route,omitempty"`
}

type Document struct {
	ExportDate      string          `json:"export_date"`
	DateRange       DateRange       `json:"date_range"`
	Metrics         json.RawMessage `json:"metrics,omitempty"`
	CategoryMetrics json.RawMessage `json:"category_metrics,omitempty"`
	SleepSummaries  json.RawMessage `json:"sleep_summaries,omitempty"`
	Workouts        []Workout       `json:"workouts,omitempty"`
	Metadata        json.RawMessage `json:"metadata,omitempty"`
	Raw             json.RawMessage `json:"-"`
}

type envelope struct {
	ExportDate string          `json:"export_date"`
	DateRange  json.RawMessage `json:"date_range"`
	Metrics    json.RawMessage `json:"metrics"`
	SyncType   string          `json:"sync_type"`
}

func Decode(r io.Reader, maxBytes int64) (Document, error) {
	if maxBytes <= 0 {
		return Document{}, fmt.Errorf("maxBytes must be positive")
	}

	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return Document{}, fmt.Errorf("read health export: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return Document{}, ErrTooLarge
	}

	var probe envelope
	if err := json.Unmarshal(data, &probe); err != nil {
		return Document{}, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	metricJSON := bytes.TrimSpace(probe.Metrics)
	if probe.SyncType != "" || (len(metricJSON) > 0 && metricJSON[0] == '{') {
		return Document{}, ErrUnsupportedFormat
	}
	if len(bytes.TrimSpace(probe.DateRange)) == 0 || len(metricJSON) == 0 || metricJSON[0] != '[' {
		return Document{}, ErrUnsupportedFormat
	}

	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		return Document{}, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	if _, err := parseTimestamp("export_date", doc.ExportDate); err != nil {
		return Document{}, err
	}
	start, err := parseTimestamp("date_range.start", doc.DateRange.Start)
	if err != nil {
		return Document{}, err
	}
	end, err := parseTimestamp("date_range.end", doc.DateRange.End)
	if err != nil {
		return Document{}, err
	}
	if end.Before(start) {
		return Document{}, fmt.Errorf("date_range.end must not be before date_range.start")
	}
	if doc.Workouts == nil {
		doc.Workouts = []Workout{}
	}
	for i, workout := range doc.Workouts {
		if workout.ID == "" || workout.Type == "" {
			return Document{}, fmt.Errorf("workouts[%d] requires id and type", i)
		}
		workoutStart, err := parseTimestamp(fmt.Sprintf("workouts[%d].start_date", i), workout.StartDate)
		if err != nil {
			return Document{}, err
		}
		workoutEnd, err := parseTimestamp(fmt.Sprintf("workouts[%d].end_date", i), workout.EndDate)
		if err != nil {
			return Document{}, err
		}
		if workoutEnd.Before(workoutStart) {
			return Document{}, fmt.Errorf("workouts[%d].end_date must not be before start_date", i)
		}
	}
	doc.Raw = append(json.RawMessage(nil), data...)
	return doc, nil
}

func parseTimestamp(field, value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, fmt.Errorf("%s is required", field)
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s must be an RFC 3339 timestamp", field)
	}
	return t, nil
}
