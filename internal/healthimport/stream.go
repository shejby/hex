package healthimport

import (
	"encoding/json"
	"fmt"
	"io"
)

// Stream validates a full HealthExport document while retaining only one workout
// at a time. Large top-level metric collections are skipped because the exact
// original export is preserved separately by the storage layer.
func Stream(r io.Reader, onWorkout func(Workout) error) (Document, int, error) {
	decoder := json.NewDecoder(r)
	var doc Document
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
			metricsToken, err := decoder.Token()
			if err != nil || metricsToken != json.Delim('[') {
				return Document{}, 0, ErrUnsupportedFormat
			}
			metricsSeen = true
			for decoder.More() {
				if err := skipValue(decoder); err != nil {
					return Document{}, 0, fmt.Errorf("%w: metrics", ErrInvalidJSON)
				}
			}
			if _, err := decoder.Token(); err != nil {
				return Document{}, 0, fmt.Errorf("%w: metrics", ErrInvalidJSON)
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
				if onWorkout != nil {
					if err := onWorkout(workout); err != nil {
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
	if _, err := parseTimestamp("export_date", doc.ExportDate); err != nil {
		return Document{}, 0, fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	start, err := parseTimestamp("date_range.start", doc.DateRange.Start)
	if err != nil {
		return Document{}, 0, fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	end, err := parseTimestamp("date_range.end", doc.DateRange.End)
	if err != nil {
		return Document{}, 0, fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	if end.Before(start) {
		return Document{}, 0, fmt.Errorf("%w: date_range.end must not be before date_range.start", ErrInvalidDocument)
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
