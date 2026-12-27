package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/shejby/hex/internal/healthimport"
	_ "modernc.org/sqlite"
)

//go:embed migrations/001_initial.sql
var initialMigration string

//go:embed migrations/002_profiles.sql
var profilesMigration string

//go:embed migrations/003_ingest_tokens.sql
var ingestTokensMigration string

//go:embed migrations/004_onboarding.sql
var onboardingMigration string

//go:embed migrations/005_workout_date_index.sql
var workoutDateIndexMigration string

//go:embed migrations/006_running_analytics_cache.sql
var runningAnalyticsCacheMigration string

//go:embed migrations/007_annual_milestone.sql
var annualMilestoneMigration string

//go:embed migrations/008_running_efforts_cache_version.sql
var runningEffortsCacheVersionMigration string

//go:embed migrations/009_sleep_recovery.sql
var sleepRecoveryMigration string

//go:embed migrations/010_long_run_goal.sql
var longRunGoalMigration string

type Store struct {
	db         *sql.DB
	archiveDir string
}

type ImportResult struct {
	ID           int64  `json:"id"`
	SHA256       string `json:"sha256"`
	Duplicate    bool   `json:"duplicate"`
	WorkoutCount int    `json:"workout_count"`
}

func Open(ctx context.Context, databasePath, archiveDir string) (*Store, error) {
	if databasePath == "" || archiveDir == "" {
		return nil, errors.New("database and archive paths are required")
	}
	if !filepath.IsAbs(databasePath) || !filepath.IsAbs(archiveDir) {
		return nil, errors.New("database and archive paths must be absolute")
	}
	databaseDir := filepath.Dir(databasePath)
	if err := os.MkdirAll(databaseDir, 0700); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}
	if err := ensurePrivateDirectory(databaseDir); err != nil {
		return nil, fmt.Errorf("database directory is not private: %w", err)
	}
	if err := os.MkdirAll(archiveDir, 0700); err != nil {
		return nil, fmt.Errorf("create archive directory: %w", err)
	}
	if err := ensurePrivateDirectory(archiveDir); err != nil {
		return nil, fmt.Errorf("archive directory is not private: %w", err)
	}

	db, err := sql.Open("sqlite", databasePath)
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	s := &Store{db: db, archiveDir: archiveDir}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to SQLite: %w", err)
	}
	if err := os.Chmod(databasePath, 0600); err != nil && !errors.Is(err, os.ErrNotExist) {
		db.Close()
		return nil, fmt.Errorf("secure database file: %w", err)
	}
	for _, pragma := range []string{"PRAGMA foreign_keys = ON", "PRAGMA journal_mode = WAL", "PRAGMA busy_timeout = 5000"} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("configure SQLite: %w", err)
		}
	}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.backfillRecoveryData(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}
	migrations := []struct {
		version int
		script  string
	}{{1, initialMigration}, {2, profilesMigration}, {3, ingestTokensMigration}, {4, onboardingMigration}, {5, workoutDateIndexMigration}, {6, runningAnalyticsCacheMigration}, {7, annualMilestoneMigration}, {8, runningEffortsCacheVersionMigration}, {9, sleepRecoveryMigration}, {10, longRunGoalMigration}}
	for _, migration := range migrations {
		var applied bool
		if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = ?)", migration.version).Scan(&applied); err != nil {
			return fmt.Errorf("check schema version %d: %w", migration.version, err)
		}
		if applied {
			continue
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin schema migration %d: %w", migration.version, err)
		}
		if _, err := tx.ExecContext(ctx, migration.script); err != nil {
			tx.Rollback()
			return fmt.Errorf("apply schema migration %d: %w", migration.version, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations(version, applied_at) VALUES(?, ?)", migration.version, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			tx.Rollback()
			return fmt.Errorf("record schema migration %d: %w", migration.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit schema migration %d: %w", migration.version, err)
		}
	}
	return nil
}

func ensurePrivateDirectory(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("path is not a directory")
	}
	permissions := info.Mode().Perm()
	if permissions&0007 != 0 {
		return errors.New("directory permissions must not grant access to other users")
	}
	if permissions&0070 != 0 && os.Geteuid() != 0 {
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || int(stat.Gid) != os.Getegid() {
			return errors.New("group permissions must be limited to the HEX service group")
		}
	}
	return nil
}

// Import keeps the original single-profile import behavior.
func (s *Store) Import(ctx context.Context, doc healthimport.Document) (ImportResult, error) {
	return s.ImportForProfile(ctx, 1, doc)
}

// ImportForProfile archives exact source bytes and indexes workouts for a profile.
// Identical source documents are recognized by SHA-256 and are not processed twice.
func (s *Store) ImportForProfile(ctx context.Context, profileID int64, doc healthimport.Document) (ImportResult, error) {
	if profileID < 1 {
		return ImportResult{}, errors.New("profile ID must be positive")
	}
	if len(doc.Raw) == 0 {
		return ImportResult{}, errors.New("source document bytes are required")
	}
	sum := sha256.Sum256(doc.Raw)
	digest := hex.EncodeToString(sum[:])
	archivePath := filepath.Join(s.archiveDir, digest[:2], digest+".json")
	if err := writePrivateFile(archivePath, doc.Raw); err != nil {
		return ImportResult{}, fmt.Errorf("preserve source document: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, fmt.Errorf("begin import transaction: %w", err)
	}
	defer tx.Rollback()

	var existingID int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM imports WHERE sha256 = ?", digest).Scan(&existingID)
	if err == nil {
		return ImportResult{ID: existingID, SHA256: digest, Duplicate: true, WorkoutCount: len(doc.Workouts)}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ImportResult{}, fmt.Errorf("check duplicate import: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `INSERT INTO imports(profile_id, sha256, export_date, range_start, range_end, workout_count, imported_at)
		VALUES(?, ?, ?, ?, ?, ?, ?)`, profileID, digest, doc.ExportDate, doc.DateRange.Start, doc.DateRange.End, len(doc.Workouts), now)
	if err != nil {
		return ImportResult{}, fmt.Errorf("record import: %w", err)
	}
	importID, err := result.LastInsertId()
	if err != nil {
		return ImportResult{}, fmt.Errorf("read import ID: %w", err)
	}
	for _, workout := range doc.Workouts {
		payload, err := json.Marshal(workout)
		if err != nil {
			return ImportResult{}, fmt.Errorf("encode workout: %w", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO workouts(profile_id, source_name, source_workout_id, workout_type, start_date, end_date, payload_json, first_import_id)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(source_name, source_workout_id) DO UPDATE SET
			profile_id=excluded.profile_id, workout_type=excluded.workout_type, start_date=excluded.start_date,
			end_date=excluded.end_date, payload_json=excluded.payload_json`,
			profileID, workout.Source.Name, workout.ID, workout.Type, workout.StartDate, workout.EndDate, string(payload), importID)
		if err != nil {
			return ImportResult{}, fmt.Errorf("store workout: %w", err)
		}
	}
	if err := s.saveHealthData(ctx, tx, profileID, doc); err != nil {
		return ImportResult{}, err
	}
	if err := markRecoveryImport(ctx, tx, importID); err != nil {
		return ImportResult{}, fmt.Errorf("mark recovery import: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM running_analytics_cache"); err != nil {
		return ImportResult{}, fmt.Errorf("invalidate running analytics cache: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM running_efforts_cache"); err != nil {
		return ImportResult{}, fmt.Errorf("invalidate running efforts cache: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return ImportResult{}, fmt.Errorf("commit import: %w", err)
	}
	return ImportResult{ID: importID, SHA256: digest, WorkoutCount: len(doc.Workouts)}, nil
}

func writePrivateFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".hex-import-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) Close() error {
	return s.db.Close()
}
