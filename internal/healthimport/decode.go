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
	ErrInvalidDocument   = errors.New("invalid health export document")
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
	Events          json.RawMessage `json:"events,omitempty"`
	Route           json.RawMessage `json:"route,omitempty"`
}

type SleepSummary struct {
	SessionStart             string  `json:"session_start"`
	SessionEnd               string  `json:"session_end"`
	TotalSleepSeconds        float64 `json:"total_sleep_seconds"`
	AwakeSeconds             float64 `json:"awake_seconds"`
	CoreSeconds              float64 `json:"core_seconds"`
	DeepSeconds              float64 `json:"deep_seconds"`
	REMSeconds               float64 `json:"rem_seconds"`
	AsleepUnspecifiedSeconds float64 `json:"asleep_unspecified_seconds"`
}

type HealthMetric struct {
	Name      string  `json:"name"`
	Timestamp string  `json:"timestamp"`
	Value     float64 `json:"value"`
	Unit      string  `json:"unit"`
}

type Document struct {
	ExportDate      string          `json:"export_date"`
	DateRange       DateRange       `json:"date_range"`
	Metrics         json.RawMessage `json:"metrics,omitempty"`
	CategoryMetrics json.RawMessage `json:"category_metrics,omitempty"`
	SleepSummaries  []SleepSummary  `json:"sleep_summaries,omitempty"`
	HealthMetrics   []HealthMetric  `json:"-"`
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
	if err := validateDocument(doc); err != nil {
		return Document{}, err
	}
	doc.HealthMetrics = decodeRecoveryMetrics(doc.Metrics)
	doc.Raw = append(json.RawMessage(nil), data...)
	return doc, nil
}

func validateDocument(doc Document) error {
	if _, err := parseTimestamp("export_date", doc.ExportDate); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	start, err := parseTimestamp("date_range.start", doc.DateRange.Start)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	end, err := parseTimestamp("date_range.end", doc.DateRange.End)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	if end.Before(start) {
		return fmt.Errorf("%w: date_range.end must not be before date_range.start", ErrInvalidDocument)
	}
	if doc.Workouts == nil {
		doc.Workouts = []Workout{}
	}
	for i, workout := range doc.Workouts {
		if err := validateWorkout(i, workout); err != nil {
			return err
		}
	}
	return nil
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

func decodeRecoveryMetrics(raw json.RawMessage) []HealthMetric {
	var metrics []struct {
		DisplayName string `json:"display_name"`
		Unit        string `json:"unit"`
		DataPoints  []struct {
			Timestamp string  `json:"timestamp"`
			StartDate string  `json:"start_date"`
			Value     float64 `json:"value"`
			Unit      string  `json:"unit"`
		} `json:"data_points"`
	}
	if json.Unmarshal(raw, &metrics) != nil {
		return nil
	}
	out := make([]HealthMetric, 0)
	for _, metric := range metrics {
		if metric.DisplayName != "Heart Rate Variability" && metric.DisplayName != "Resting Heart Rate" {
			continue
		}
		for _, point := range metric.DataPoints {
			timestamp := point.Timestamp
			if timestamp == "" {
				timestamp = point.StartDate
			}
			if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil {
				continue
			}
			unit := point.Unit
			if unit == "" {
				unit = metric.Unit
			}
			out = append(out, HealthMetric{Name: metric.DisplayName, Timestamp: timestamp, Value: point.Value, Unit: unit})
		}
	}
	return out
}
