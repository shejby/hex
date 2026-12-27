package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/shejby/hex/internal/healthimport"
)

// ImportReader streams the source to a private archive and indexes one workout at a time.
func (s *Store) ImportReader(ctx context.Context, profileID int64, source io.Reader, maxBytes int64) (ImportResult, error) {
	if profileID < 1 {
		return ImportResult{}, errors.New("profile ID must be positive")
	}
	if maxBytes <= 0 {
		return ImportResult{}, errors.New("maximum import size must be positive")
	}

	temporary, err := os.CreateTemp(s.archiveDir, ".hex-upload-*")
	if err != nil {
		return ImportResult{}, fmt.Errorf("create import staging file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(temporary, hash), io.LimitReader(source, maxBytes+1))
	if copyErr != nil {
		temporary.Close()
		return ImportResult{}, fmt.Errorf("receive import: %w", copyErr)
	}
	if written > maxBytes {
		temporary.Close()
		return ImportResult{}, healthimport.ErrTooLarge
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return ImportResult{}, fmt.Errorf("sync staged import: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return ImportResult{}, fmt.Errorf("close staged import: %w", err)
	}

	digest := hex.EncodeToString(hash.Sum(nil))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, fmt.Errorf("begin import transaction: %w", err)
	}
	defer tx.Rollback()
	var existingID int64
	var existingWorkoutCount int
	err = tx.QueryRowContext(ctx, "SELECT id, workout_count FROM imports WHERE sha256 = ?", digest).Scan(&existingID, &existingWorkoutCount)
	if err == nil {
		return ImportResult{ID: existingID, SHA256: digest, Duplicate: true, WorkoutCount: existingWorkoutCount}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ImportResult{}, fmt.Errorf("check duplicate import: %w", err)
	}

	archivePath := filepath.Join(s.archiveDir, digest[:2], digest+".json")
	if err := os.MkdirAll(filepath.Dir(archivePath), 0700); err != nil {
		return ImportResult{}, fmt.Errorf("create import archive directory: %w", err)
	}
	archiveCreated := false
	if _, err := os.Stat(archivePath); errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(temporaryPath, archivePath); err != nil {
			return ImportResult{}, fmt.Errorf("preserve source document: %w", err)
		}
		archiveCreated = true
	} else if err != nil {
		return ImportResult{}, fmt.Errorf("inspect import archive: %w", err)
	}
	removeArchiveOnFailure := func() {
		if archiveCreated {
			_ = os.Remove(archivePath)
		}
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, "INSERT INTO imports(profile_id, sha256, export_date, range_start, range_end, workout_count, imported_at) VALUES(?, ?, '', '', '', 0, ?)", profileID, digest, now)
	if err != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("record import: %w", err)
	}
	importID, err := result.LastInsertId()
	if err != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("read import ID: %w", err)
	}

	archive, err := os.Open(archivePath)
	if err != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("open preserved source document: %w", err)
	}
	doc, workoutCount, decodeErr := healthimport.StreamWithCallbacks(archive, healthimport.StreamCallbacks{
		Workout: func(workout healthimport.Workout) error {
			payload, err := json.Marshal(workout)
			if err != nil {
				return fmt.Errorf("encode workout: %w", err)
			}
			_, err = tx.ExecContext(ctx, "INSERT INTO workouts(profile_id, source_name, source_workout_id, workout_type, start_date, end_date, payload_json, first_import_id) VALUES(?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(source_name, source_workout_id) DO UPDATE SET profile_id=excluded.profile_id, workout_type=excluded.workout_type, start_date=excluded.start_date, end_date=excluded.end_date, payload_json=excluded.payload_json", profileID, workout.Source.Name, workout.ID, workout.Type, workout.StartDate, workout.EndDate, string(payload), importID)
			if err != nil {
				return fmt.Errorf("store workout: %w", err)
			}
			return nil
		},
		Sleep: func(value healthimport.SleepSummary) error {
			return saveSleep(ctx, tx, profileID, value)
		},
		Metric: func(value healthimport.HealthMetric) error {
			return saveMetric(ctx, tx, profileID, value)
		},
	})
	closeErr := archive.Close()
	if decodeErr != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("decode source document: %w", decodeErr)
	}
	if closeErr != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("close source document: %w", closeErr)
	}
	if err := markRecoveryImport(ctx, tx, importID); err != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("mark recovery import: %w", err)
	}
	_, err = tx.ExecContext(ctx, "UPDATE imports SET export_date=?, range_start=?, range_end=?, workout_count=? WHERE id=?", doc.ExportDate, doc.DateRange.Start, doc.DateRange.End, workoutCount, importID)
	if err != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("update import metadata: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM running_analytics_cache"); err != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("invalidate running analytics cache: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM running_efforts_cache"); err != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("invalidate running efforts cache: %w", err)
	}
	if err := tx.Commit(); err != nil {
		removeArchiveOnFailure()
		return ImportResult{}, fmt.Errorf("commit import: %w", err)
	}
	return ImportResult{ID: importID, SHA256: digest, WorkoutCount: workoutCount}, nil
}
