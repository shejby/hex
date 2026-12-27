package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/shejby/hex/internal/healthimport"
)

type recoveryImport struct {
	id        int64
	profileID int64
	sha256    string
}

// backfillRecoveryData indexes sleep and recovery metrics from archives created
// before those data types were supported. It is idempotent and keeps archives untouched.
func (s *Store) backfillRecoveryData(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, i.profile_id, i.sha256
		FROM imports i LEFT JOIN recovery_imports ri ON ri.import_id = i.id
		WHERE ri.import_id IS NULL ORDER BY i.id`)
	if err != nil {
		return fmt.Errorf("list imports needing recovery backfill: %w", err)
	}
	pending := make([]recoveryImport, 0)
	for rows.Next() {
		var item recoveryImport
		if err := rows.Scan(&item.id, &item.profileID, &item.sha256); err != nil {
			rows.Close()
			return fmt.Errorf("scan recovery backfill import: %w", err)
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate recovery backfill imports: %w", err)
	}
	rows.Close()

	for _, item := range pending {
		archivePath := filepath.Join(s.archiveDir, item.sha256[:2], item.sha256+".json")
		archive, err := os.Open(archivePath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("open archived import %d for recovery backfill: %w", item.id, err)
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			archive.Close()
			return fmt.Errorf("begin recovery backfill for import %d: %w", item.id, err)
		}
		_, _, decodeErr := healthimport.StreamWithCallbacks(archive, healthimport.StreamCallbacks{
			Sleep: func(value healthimport.SleepSummary) error {
				return saveSleep(ctx, tx, item.profileID, value)
			},
			Metric: func(value healthimport.HealthMetric) error {
				return saveMetric(ctx, tx, item.profileID, value)
			},
		})
		closeErr := archive.Close()
		if decodeErr != nil || closeErr != nil {
			tx.Rollback()
			// A malformed historical archive must not prevent HEX from starting.
			continue
		}
		if err := markRecoveryImport(ctx, tx, item.id); err != nil {
			tx.Rollback()
			return fmt.Errorf("mark recovery backfill for import %d: %w", item.id, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit recovery backfill for import %d: %w", item.id, err)
		}
	}
	return nil
}

func markRecoveryImport(ctx context.Context, tx *sql.Tx, importID int64) error {
	_, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO recovery_imports(import_id, processed_at) VALUES(?, ?)", importID, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}
