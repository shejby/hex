package storage

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/shejby/hex/internal/healthimport"
)

type SleepRecord struct {
	SessionStart             string  `json:"session_start"`
	SessionEnd               string  `json:"session_end"`
	TotalSleepSeconds        float64 `json:"total_sleep_seconds"`
	AwakeSeconds             float64 `json:"awake_seconds"`
	CoreSeconds              float64 `json:"core_seconds"`
	DeepSeconds              float64 `json:"deep_seconds"`
	REMSeconds               float64 `json:"rem_seconds"`
	AsleepUnspecifiedSeconds float64 `json:"asleep_unspecified_seconds"`
}

type RecoveryMetricRecord struct {
	Name      string  `json:"name"`
	Timestamp string  `json:"timestamp"`
	Value     float64 `json:"value"`
	Unit      string  `json:"unit"`
}

type RecoveryData struct {
	Sleep   []SleepRecord          `json:"sleep"`
	Metrics []RecoveryMetricRecord `json:"metrics"`
}

func saveSleep(ctx context.Context, tx *sql.Tx, profileID int64, value healthimport.SleepSummary) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO sleep_sessions(profile_id,session_start,session_end,total_sleep_seconds,awake_seconds,core_seconds,deep_seconds,rem_seconds,asleep_unspecified_seconds) VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(profile_id,session_start,session_end) DO UPDATE SET total_sleep_seconds=excluded.total_sleep_seconds,awake_seconds=excluded.awake_seconds,core_seconds=excluded.core_seconds,deep_seconds=excluded.deep_seconds,rem_seconds=excluded.rem_seconds,asleep_unspecified_seconds=excluded.asleep_unspecified_seconds`,
		profileID, value.SessionStart, value.SessionEnd, value.TotalSleepSeconds, value.AwakeSeconds, value.CoreSeconds, value.DeepSeconds, value.REMSeconds, value.AsleepUnspecifiedSeconds)
	if err != nil {
		return fmt.Errorf("store sleep session: %w", err)
	}
	return nil
}

func saveMetric(ctx context.Context, tx *sql.Tx, profileID int64, value healthimport.HealthMetric) error {
	if value.Name != "Heart Rate Variability" && value.Name != "Resting Heart Rate" {
		return nil
	}
	if value.Value <= 0 {
		return nil
	}
	if (value.Name == "Heart Rate Variability" && value.Unit != "ms") || (value.Name == "Resting Heart Rate" && value.Unit != "bpm") {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO recovery_metrics(profile_id,metric_name,timestamp,value,unit) VALUES(?,?,?,?,?)
		ON CONFLICT(profile_id,metric_name,timestamp,unit) DO UPDATE SET value=excluded.value`, profileID, value.Name, value.Timestamp, value.Value, value.Unit)
	if err != nil {
		return fmt.Errorf("store recovery metric: %w", err)
	}
	return nil
}

func (s *Store) saveHealthData(ctx context.Context, tx *sql.Tx, profileID int64, doc healthimport.Document) error {
	for _, value := range doc.SleepSummaries {
		if err := saveSleep(ctx, tx, profileID, value); err != nil {
			return err
		}
	}
	for _, value := range doc.HealthMetrics {
		if err := saveMetric(ctx, tx, profileID, value); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetRecoveryData(ctx context.Context, profileID int64, from string, limit int) (RecoveryData, error) {
	if limit < 1 || limit > 1000 {
		limit = 365
	}
	data := RecoveryData{Sleep: []SleepRecord{}, Metrics: []RecoveryMetricRecord{}}
	rows, err := s.db.QueryContext(ctx, `SELECT session_start,session_end,total_sleep_seconds,awake_seconds,core_seconds,deep_seconds,rem_seconds,asleep_unspecified_seconds FROM sleep_sessions WHERE profile_id=? AND (?='' OR session_start>=?) ORDER BY session_start DESC LIMIT ?`, profileID, from, from, limit)
	if err != nil {
		return data, err
	}
	for rows.Next() {
		var item SleepRecord
		if err := rows.Scan(&item.SessionStart, &item.SessionEnd, &item.TotalSleepSeconds, &item.AwakeSeconds, &item.CoreSeconds, &item.DeepSeconds, &item.REMSeconds, &item.AsleepUnspecifiedSeconds); err != nil {
			rows.Close()
			return data, err
		}
		data.Sleep = append(data.Sleep, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return data, err
	}
	rows.Close()
	rows, err = s.db.QueryContext(ctx, `SELECT metric_name,timestamp,value,unit FROM recovery_metrics WHERE profile_id=? AND (?='' OR timestamp>=?) ORDER BY timestamp DESC LIMIT ?`, profileID, from, from, limit*2)
	if err != nil {
		return data, err
	}
	defer rows.Close()
	for rows.Next() {
		var item RecoveryMetricRecord
		if err := rows.Scan(&item.Name, &item.Timestamp, &item.Value, &item.Unit); err != nil {
			return data, err
		}
		data.Metrics = append(data.Metrics, item)
	}
	return data, rows.Err()
}
