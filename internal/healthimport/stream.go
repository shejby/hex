package healthimport

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

type StreamCallbacks struct {
	Workout func(Workout) error
	Sleep   func(SleepSummary) error
	Metric  func(HealthMetric) error
}

func Stream(r io.Reader, onWorkout func(Workout) error) (Document, int, error) {
	return StreamWithCallbacks(r, StreamCallbacks{Workout: onWorkout})
}

func StreamWithCallbacks(r io.Reader, callbacks StreamCallbacks) (Document, int, error) {
	decoder := json.NewDecoder(r)
	doc := Document{}
	workoutCount := 0
	metricsSeen := false
	syncType := ""
	token, err := decoder.Token()
	if err != nil {
		return Document{}, 0, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	if token != json.Delim('{') {
		return Document{}, 0, ErrUnsupportedFormat
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return Document{}, 0, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
		}
		key, ok := keyToken.(string)
		if !ok {
			return Document{}, 0, ErrInvalidJSON
		}
		switch key {
		case "export_date":
			if err := decoder.Decode(&doc.ExportDate); err != nil {
				return Document{}, 0, fmt.Errorf("%w: export_date", ErrInvalidJSON)
			}
		case "date_range":
			if err := decoder.Decode(&doc.DateRange); err != nil {
				return Document{}, 0, fmt.Errorf("%w: date_range", ErrInvalidJSON)
			}
		case "sync_type":
			if err := decoder.Decode(&syncType); err != nil {
				return Document{}, 0, fmt.Errorf("%w: sync_type", ErrInvalidJSON)
			}
		case "metrics":
			arrayToken, err := decoder.Token()
			if err != nil || arrayToken != json.Delim('[') {
				return Document{}, 0, ErrUnsupportedFormat
			}
			metricsSeen = true
			for decoder.More() {
				var metric struct {
					DisplayName string `json:"display_name"`
					Unit        string `json:"unit"`
					DataPoints  []struct {
						Timestamp string  `json:"timestamp"`
						StartDate string  `json:"start_date"`
						Value     float64 `json:"value"`
						Unit      string  `json:"unit"`
					} `json:"data_points"`
				}
				if err := decoder.Decode(&metric); err != nil {
					return Document{}, 0, fmt.Errorf("%w: metrics", ErrInvalidJSON)
				}
				name := strings.ToLower(strings.TrimSpace(metric.DisplayName))
				if name != "heart rate variability" && name != "resting heart rate" {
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
					item := HealthMetric{Name: metric.DisplayName, Timestamp: timestamp, Value: point.Value, Unit: unit}
					doc.HealthMetrics = append(doc.HealthMetrics, item)
					if callbacks.Metric != nil {
						if err := callbacks.Metric(item); err != nil {
							return Document{}, 0, fmt.Errorf("store health metric: %w", err)
						}
					}
				}
			}
			if _, err := decoder.Token(); err != nil {
				return Document{}, 0, fmt.Errorf("%w: metrics", ErrInvalidJSON)
			}
		case "sleep_summaries":
			arrayToken, err := decoder.Token()
			if err != nil {
				return Document{}, 0, fmt.Errorf("%w: sleep_summaries", ErrInvalidJSON)
			}
			if arrayToken == nil {
				break
			}
			if arrayToken != json.Delim('[') {
				return Document{}, 0, ErrUnsupportedFormat
			}
			for decoder.More() {
				var item SleepSummary
				if err := decoder.Decode(&item); err != nil {
					return Document{}, 0, fmt.Errorf("%w: sleep_summaries", ErrInvalidJSON)
				}
				if _, err := time.Parse(time.RFC3339Nano, item.SessionStart); err != nil {
					continue
				}
				if _, err := time.Parse(time.RFC3339Nano, item.SessionEnd); err != nil {
					continue
				}
				doc.SleepSummaries = append(doc.SleepSummaries, item)
				if callbacks.Sleep != nil {
					if err := callbacks.Sleep(item); err != nil {
						return Document{}, 0, fmt.Errorf("store sleep summary: %w", err)
					}
				}
			}
			if _, err := decoder.Token(); err != nil {
				return Document{}, 0, fmt.Errorf("%w: end of sleep_summaries", ErrInvalidJSON)
			}
		case "workouts":
			arrayToken, err := decoder.Token()
			if err != nil {
				return Document{}, 0, fmt.Errorf("%w: workouts", ErrInvalidJSON)
			}
			if arrayToken == nil {
				break
			}
			if arrayToken != json.Delim('[') {
				return Document{}, 0, ErrUnsupportedFormat
			}
			for decoder.More() {
				var workout Workout
				if err := decoder.Decode(&workout); err != nil {
					return Document{}, 0, fmt.Errorf("%w: workouts[%d]", ErrInvalidJSON, workoutCount)
				}
				if err := validateWorkout(workoutCount, workout); err != nil {
					return Document{}, 0, err
				}
				if callbacks.Workout != nil {
					if err := callbacks.Workout(workout); err != nil {
						return Document{}, 0, fmt.Errorf("store workout %d: %w", workoutCount, err)
					}
				}
				workoutCount++
			}
			if _, err := decoder.Token(); err != nil {
				return Document{}, 0, fmt.Errorf("%w: end of workouts", ErrInvalidJSON)
			}
		default:
			if err := skipValue(decoder); err != nil {
				return Document{}, 0, fmt.Errorf("%w: field %q", ErrInvalidJSON, key)
			}
		}
	}
	if _, err := decoder.Token(); err != nil {
		return Document{}, 0, fmt.Errorf("%w: end of document", ErrInvalidJSON)
	}
	if token, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return Document{}, 0, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
		}
		return Document{}, 0, fmt.Errorf("%w: unexpected trailing token %v", ErrInvalidJSON, token)
	}
	if syncType != "" || !metricsSeen {
		return Document{}, 0, ErrUnsupportedFormat
	}
	if err := validateDocument(doc); err != nil {
		return Document{}, 0, err
	}
	return doc, workoutCount, nil
}

func validateWorkout(index int, workout Workout) error {
	if workout.ID == "" || workout.Type == "" {
		return fmt.Errorf("%w: workouts[%d] requires id and type", ErrInvalidDocument, index)
	}
	start, err := parseTimestamp(fmt.Sprintf("workouts[%d].start_date", index), workout.StartDate)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	end, err := parseTimestamp(fmt.Sprintf("workouts[%d].end_date", index), workout.EndDate)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	if end.Before(start) {
		return fmt.Errorf("%w: workouts[%d].end_date must not be before start_date", ErrInvalidDocument, index)
	}
	return nil
}

func skipValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		for decoder.More() {
			if _, err := decoder.Token(); err != nil {
				return err
			}
			if err := skipValue(decoder); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	case '[':
		for decoder.More() {
			if err := skipValue(decoder); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	default:
		return fmt.Errorf("unexpected delimiter %q", delim)
	}
}
