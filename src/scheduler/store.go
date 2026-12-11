package scheduler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const scheduledItemColumns = `
	id, name, description, kind, status, schedule_expr, run_at, timezone,
	one_shot, snooze_minutes, speak_text, sound_enabled, speak_enabled,
	prompt, target_agent, allowed_capabilities_json, notify_mode, last_output_hash,
	smart_json, steps_json, preset_id, next_run_at, last_run_at, snoozed_until,
	deferred_count, run_count, last_status, last_error, last_output, created_at, updated_at
`

// SQLiteStore persists scheduled items and execution history in SQLite WAL mode.
type SQLiteStore struct {
	db        *sql.DB
	ownsDB    bool
}

// NewSQLiteStore wraps an existing *sql.DB connection and initializes scheduler tables.
func NewSQLiteStore(db *sql.DB) (*SQLiteStore, error) {
	if db == nil {
		return nil, errors.New("sqlite db handle cannot be nil")
	}
	s := &SQLiteStore{db: db}
	if err := s.InitSchema(); err != nil {
		return nil, err
	}
	return s, nil
}

// OpenSQLiteStore opens a dedicated SQLite WAL database at dbPath for standalone/test usage.
func OpenSQLiteStore(dbPath string) (*SQLiteStore, error) {
	if strings.TrimSpace(dbPath) == "" {
		return nil, errors.New("dbPath cannot be empty")
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open scheduler sqlite db: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA busy_timeout = 5000;",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("failed to execute %q: %w", pragma, err)
		}
	}
	store, err := NewSQLiteStore(db)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	store.ownsDB = true
	return store, nil
}

// Close closes the database handle only if opened exclusively by this store.
func (s *SQLiteStore) Close() error {
	if s.ownsDB && s.db != nil {
		return s.db.Close()
	}
	return nil
}

// InitSchema creates scheduler tables and indexes if absent.
func (s *SQLiteStore) InitSchema() error {
	ddl := `
	CREATE TABLE IF NOT EXISTS scheduled_items (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL,
		status TEXT NOT NULL,
		schedule_expr TEXT NOT NULL DEFAULT '',
		run_at TIMESTAMP NULL,
		timezone TEXT NOT NULL DEFAULT 'UTC',
		one_shot BOOLEAN NOT NULL DEFAULT 0,
		snooze_minutes INTEGER NOT NULL DEFAULT 5,
		speak_text TEXT NOT NULL DEFAULT '',
		sound_enabled BOOLEAN NOT NULL DEFAULT 1,
		speak_enabled BOOLEAN NOT NULL DEFAULT 0,
		prompt TEXT NOT NULL DEFAULT '',
		target_agent TEXT NOT NULL DEFAULT '',
		allowed_capabilities_json TEXT NOT NULL DEFAULT '[]',
		notify_mode TEXT NOT NULL DEFAULT 'always',
		last_output_hash TEXT NOT NULL DEFAULT '',
		smart_json TEXT NOT NULL DEFAULT '',
		steps_json TEXT NOT NULL DEFAULT '[]',
		preset_id TEXT NOT NULL DEFAULT '',
		next_run_at TIMESTAMP NULL,
		last_run_at TIMESTAMP NULL,
		snoozed_until TIMESTAMP NULL,
		deferred_count INTEGER NOT NULL DEFAULT 0,
		run_count INTEGER NOT NULL DEFAULT 0,
		last_status TEXT NOT NULL DEFAULT '',
		last_error TEXT NOT NULL DEFAULT '',
		last_output TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);

	CREATE TABLE IF NOT EXISTS scheduler_run_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		item_id TEXT NOT NULL,
		item_name TEXT NOT NULL,
		kind TEXT NOT NULL,
		session_id TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		notified BOOLEAN NOT NULL DEFAULT 0,
		output_summary TEXT NOT NULL DEFAULT '',
		error_message TEXT NOT NULL DEFAULT '',
		defer_reason TEXT NOT NULL DEFAULT '',
		duration_ms INTEGER NOT NULL DEFAULT 0,
		executed_at TIMESTAMP NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_sched_status_next ON scheduled_items(status, next_run_at);
	CREATE INDEX IF NOT EXISTS idx_sched_history_item ON scheduler_run_history(item_id, id DESC);
	`
	if _, err := s.db.Exec(ddl); err != nil {
		return fmt.Errorf("failed to initialize scheduler schema: %w", err)
	}
	return nil
}

// CreateItem inserts a new scheduled item into SQLite.
func (s *SQLiteStore) CreateItem(ctx context.Context, item ScheduledItem) error {
	capsJSON, smartJSON, stepsJSON, err := marshalItemFields(item)
	if err != nil {
		return err
	}

	query := `
	INSERT INTO scheduled_items (
		` + scheduledItemColumns + `
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`
	_, err = s.db.ExecContext(ctx, query,
		item.ID, item.Name, item.Description, string(item.Kind), string(item.Status),
		item.ScheduleExpr, nullableTime(item.RunAt), item.Timezone,
		item.OneShot, item.SnoozeMinutes, item.SpeakText, item.SoundEnabled, item.SpeakEnabled,
		item.Prompt, item.TargetAgent, capsJSON, string(item.NotifyMode), item.LastOutputHash,
		smartJSON, stepsJSON, item.PresetID, nullableTime(item.NextRunAt), nullableTime(item.LastRunAt),
		nullableTime(item.SnoozedUntil), item.DeferredCount, item.RunCount, item.LastStatus,
		item.LastError, item.LastOutput, item.CreatedAt.UTC(), item.UpdatedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("failed to create scheduled item %q: %w", item.ID, err)
	}
	return nil
}

// UpdateItem persists all mutable fields of a scheduled item.
func (s *SQLiteStore) UpdateItem(ctx context.Context, item ScheduledItem) error {
	capsJSON, smartJSON, stepsJSON, err := marshalItemFields(item)
	if err != nil {
		return err
	}

	query := `
	UPDATE scheduled_items SET
		name = ?, description = ?, kind = ?, status = ?, schedule_expr = ?,
		run_at = ?, timezone = ?, one_shot = ?, snooze_minutes = ?,
		speak_text = ?, sound_enabled = ?, speak_enabled = ?,
		prompt = ?, target_agent = ?, allowed_capabilities_json = ?,
		notify_mode = ?, last_output_hash = ?, smart_json = ?, steps_json = ?,
		preset_id = ?, next_run_at = ?, last_run_at = ?, snoozed_until = ?,
		deferred_count = ?, run_count = ?, last_status = ?, last_error = ?,
		last_output = ?, updated_at = ?
	WHERE id = ?;
	`
	res, err := s.db.ExecContext(ctx, query,
		item.Name, item.Description, string(item.Kind), string(item.Status), item.ScheduleExpr,
		nullableTime(item.RunAt), item.Timezone, item.OneShot, item.SnoozeMinutes,
		item.SpeakText, item.SoundEnabled, item.SpeakEnabled,
		item.Prompt, item.TargetAgent, capsJSON,
		string(item.NotifyMode), item.LastOutputHash, smartJSON, stepsJSON,
		item.PresetID, nullableTime(item.NextRunAt), nullableTime(item.LastRunAt), nullableTime(item.SnoozedUntil),
		item.DeferredCount, item.RunCount, item.LastStatus, item.LastError,
		item.LastOutput, item.UpdatedAt.UTC(), item.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update scheduled item %q: %w", item.ID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrItemNotFound
	}
	return nil
}

// GetItem retrieves a single scheduled item by ID.
func (s *SQLiteStore) GetItem(ctx context.Context, id string) (*ScheduledItem, error) {
	query := `SELECT ` + scheduledItemColumns + ` FROM scheduled_items WHERE id = ?;`
	row := s.db.QueryRowContext(ctx, query, id)
	item, err := scanScheduledItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrItemNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to fetch scheduled item %q: %w", id, err)
	}
	return item, nil
}

// ListItems retrieves scheduled items filtered by kind and status.
func (s *SQLiteStore) ListItems(ctx context.Context, filter ItemFilter) ([]ScheduledItem, error) {
	var clauses []string
	var args []interface{}
	if filter.Kind != "" {
		clauses = append(clauses, "kind = ?")
		args = append(args, string(filter.Kind))
	}
	if filter.Status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, string(filter.Status))
	}

	query := `SELECT ` + scheduledItemColumns + ` FROM scheduled_items`
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY created_at DESC;"

	return s.queryItems(ctx, query, args...)
}

// ListDueItems returns active or snoozed items whose next trigger time has elapsed by `now`.
func (s *SQLiteStore) ListDueItems(ctx context.Context, now time.Time) ([]ScheduledItem, error) {
	utcNow := now.UTC()
	query := `
	SELECT ` + scheduledItemColumns + `
	FROM scheduled_items
	WHERE (status = ? AND next_run_at IS NOT NULL AND next_run_at <= ?)
	   OR (status = ? AND snoozed_until IS NOT NULL AND snoozed_until <= ?)
	ORDER BY COALESCE(snoozed_until, next_run_at) ASC;
	`
	return s.queryItems(ctx, query, string(StatusActive), utcNow, string(StatusSnoozed), utcNow)
}

// DeleteItem removes a scheduled item by ID.
func (s *SQLiteStore) DeleteItem(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM scheduled_items WHERE id = ?;`, id)
	if err != nil {
		return fmt.Errorf("failed to delete scheduled item %q: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrItemNotFound
	}
	return nil
}

// RecordRun inserts an execution history record.
func (s *SQLiteStore) RecordRun(ctx context.Context, rec RunRecord) error {
	if rec.ExecutedAt.IsZero() {
		rec.ExecutedAt = time.Now().UTC()
	}
	query := `
	INSERT INTO scheduler_run_history (
		item_id, item_name, kind, session_id, status, notified,
		output_summary, error_message, defer_reason, duration_ms, executed_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`
	_, err := s.db.ExecContext(ctx, query,
		rec.ItemID, rec.ItemName, string(rec.Kind), rec.SessionID, string(rec.Status),
		rec.Notified, rec.OutputSummary, rec.ErrorMessage, rec.DeferReason,
		rec.DurationMs, rec.ExecutedAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("failed to record scheduler run for %q: %w", rec.ItemID, err)
	}
	return nil
}

// ListHistory retrieves execution history records (optionally filtered by itemID).
func (s *SQLiteStore) ListHistory(ctx context.Context, itemID string, limit int) ([]RunRecord, error) {
	if limit <= 0 {
		limit = 25
	}
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(itemID) != "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, item_id, item_name, kind, session_id, status, notified,
			       output_summary, error_message, defer_reason, duration_ms, executed_at
			FROM scheduler_run_history
			WHERE item_id = ?
			ORDER BY id DESC LIMIT ?;`, itemID, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, item_id, item_name, kind, session_id, status, notified,
			       output_summary, error_message, defer_reason, duration_ms, executed_at
			FROM scheduler_run_history
			ORDER BY id DESC LIMIT ?;`, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to list scheduler history: %w", err)
	}
	defer rows.Close()

	var records []RunRecord
	for rows.Next() {
		var r RunRecord
		var kindStr, statusStr string
		if err := rows.Scan(
			&r.ID, &r.ItemID, &r.ItemName, &kindStr, &r.SessionID, &statusStr,
			&r.Notified, &r.OutputSummary, &r.ErrorMessage, &r.DeferReason,
			&r.DurationMs, &r.ExecutedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan run record: %w", err)
		}
		r.Kind = ItemKind(kindStr)
		r.Status = RunStatus(statusStr)
		records = append(records, r)
	}
	return records, rows.Err()
}

// CountRuns returns the total number of logged scheduler runs.
func (s *SQLiteStore) CountRuns(ctx context.Context) (int, error) {
	var total int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduler_run_history;`).Scan(&total)
	return total, err
}

func (s *SQLiteStore) queryItems(ctx context.Context, query string, args ...interface{}) ([]ScheduledItem, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query scheduled items: %w", err)
	}
	defer rows.Close()

	var items []ScheduledItem
	for rows.Next() {
		item, err := scanScheduledItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

type rowScanner interface {
	Scan(dest ...interface{}) error
}

func scanScheduledItem(row rowScanner) (*ScheduledItem, error) {
	var item ScheduledItem
	var kindStr, statusStr, notifyStr string
	var capsJSON, smartJSON, stepsJSON string
	var runAt, nextRun, lastRun, snoozedUntil sql.NullTime

	err := row.Scan(
		&item.ID, &item.Name, &item.Description, &kindStr, &statusStr,
		&item.ScheduleExpr, &runAt, &item.Timezone,
		&item.OneShot, &item.SnoozeMinutes, &item.SpeakText, &item.SoundEnabled, &item.SpeakEnabled,
		&item.Prompt, &item.TargetAgent, &capsJSON, &notifyStr, &item.LastOutputHash,
		&smartJSON, &stepsJSON, &item.PresetID, &nextRun, &lastRun, &snoozedUntil,
		&item.DeferredCount, &item.RunCount, &item.LastStatus, &item.LastError,
		&item.LastOutput, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	item.Kind = ItemKind(kindStr)
	item.Status = ItemStatus(statusStr)
	item.NotifyMode = NotifyMode(notifyStr)
	item.RunAt = timePtrFromNull(runAt)
	item.NextRunAt = timePtrFromNull(nextRun)
	item.LastRunAt = timePtrFromNull(lastRun)
	item.SnoozedUntil = timePtrFromNull(snoozedUntil)

	if capsJSON != "" {
		_ = json.Unmarshal([]byte(capsJSON), &item.AllowedCapabilities)
	}
	if smartJSON != "" {
		var sc SmartCondition
		if err := json.Unmarshal([]byte(smartJSON), &sc); err == nil {
			item.Smart = &sc
		}
	}
	if stepsJSON != "" {
		_ = json.Unmarshal([]byte(stepsJSON), &item.Steps)
	}
	return &item, nil
}

func marshalItemFields(item ScheduledItem) (string, string, string, error) {
	capsBytes, err := json.Marshal(item.AllowedCapabilities)
	if err != nil {
		return "", "", "", fmt.Errorf("marshal capabilities: %w", err)
	}
	smartStr := ""
	if item.Smart != nil {
		smartBytes, err := json.Marshal(item.Smart)
		if err != nil {
			return "", "", "", fmt.Errorf("marshal smart condition: %w", err)
		}
		smartStr = string(smartBytes)
	}
	stepsBytes, err := json.Marshal(item.Steps)
	if err != nil {
		return "", "", "", fmt.Errorf("marshal steps: %w", err)
	}
	return string(capsBytes), smartStr, string(stepsBytes), nil
}

func nullableTime(t *time.Time) interface{} {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UTC()
}

func timePtrFromNull(nt sql.NullTime) *time.Time {
	if !nt.Valid || nt.Time.IsZero() {
		return nil
	}
	t := nt.Time.UTC()
	return &t
}
