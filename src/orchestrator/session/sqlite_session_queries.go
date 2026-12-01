package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"assistant/src/gateway"

	"github.com/google/uuid"
)

const sessionSelectColumns = `
	session_id, user_id, channel, title, status, active_agent,
	summary, summary_up_to_id, last_turn_id, working_state_json, message_count,
	created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSession(row rowScanner) (*Session, error) {
	var sess Session
	var chStr, statusStr string
	err := row.Scan(
		&sess.SessionID,
		&sess.UserID,
		&chStr,
		&sess.Title,
		&statusStr,
		&sess.ActiveAgent,
		&sess.Summary,
		&sess.SummaryUpToID,
		&sess.LastTurnID,
		&sess.WorkingStateJSON,
		&sess.MessageCount,
		&sess.CreatedAt,
		&sess.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	sess.Channel = gateway.ClientType(chStr)
	if statusStr == "" {
		sess.Status = SessionStatusActive
	} else {
		sess.Status = SessionStatus(statusStr)
	}
	return &sess, nil
}

// GetSession retrieves a session by ID, returning ErrSessionNotFound when absent.
func (s *SQLiteStore) GetSession(ctx context.Context, sessionID string) (*Session, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrEmptySessionID
	}

	query := `SELECT ` + sessionSelectColumns + ` FROM sessions WHERE session_id = ?;`
	sess, err := scanSession(s.db.QueryRowContext(ctx, query, sessionID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get session %q: %w", sessionID, err)
	}
	return sess, nil
}

// ListSessions returns sessions matching the provided filter ordered by updated_at descending.
func (s *SQLiteStore) ListSessions(ctx context.Context, filter SessionFilter) ([]Session, error) {
	where, args := buildSessionFilterClause(filter)
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	query := `SELECT ` + sessionSelectColumns + ` FROM sessions` + where + ` ORDER BY updated_at DESC LIMIT ? OFFSET ?;`
	args = append(args, limit, offset)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan session row: %w", err)
		}
		sessions = append(sessions, *sess)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sessions rows iteration error: %w", err)
	}
	return sessions, nil
}

func buildSessionFilterClause(filter SessionFilter) (string, []any) {
	var clauses []string
	var args []any

	if filter.UserID != "" {
		clauses = append(clauses, "user_id = ?")
		args = append(args, filter.UserID)
	}
	if filter.Channel != "" {
		clauses = append(clauses, "channel = ?")
		args = append(args, string(filter.Channel))
	}
	if filter.Status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, string(filter.Status))
	} else if !filter.IncludeArchived {
		clauses = append(clauses, "status != ?")
		args = append(args, string(SessionStatusArchived))
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		like := "%" + q + "%"
		clauses = append(clauses, "(session_id LIKE ? OR title LIKE ? OR summary LIKE ?)")
		args = append(args, like, like, like)
	}

	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

// UpdateSession applies partial updates to an existing session and returns the updated record.
func (s *SQLiteStore) UpdateSession(ctx context.Context, sessionID string, patch SessionPatch) (*Session, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrEmptySessionID
	}

	sets, args := buildSessionUpdateClauses(patch)
	sets = append(sets, "updated_at = ?")
	args = append(args, time.Now().UTC(), sessionID)

	query := fmt.Sprintf(`UPDATE sessions SET %s WHERE session_id = ? RETURNING %s;`, strings.Join(sets, ", "), sessionSelectColumns)
	sess, err := scanSession(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to update session %q: %w", sessionID, err)
	}
	return sess, nil
}

func buildSessionUpdateClauses(patch SessionPatch) ([]string, []any) {
	var sets []string
	var args []any

	if patch.Title != nil {
		sets = append(sets, "title = ?")
		args = append(args, *patch.Title)
	}
	if patch.Status != nil {
		sets = append(sets, "status = ?")
		args = append(args, string(*patch.Status))
	}
	if patch.ActiveAgent != nil {
		sets = append(sets, "active_agent = ?")
		args = append(args, *patch.ActiveAgent)
	}
	if patch.Summary != nil {
		sets = append(sets, "summary = ?")
		args = append(args, *patch.Summary)
	}
	if patch.SummaryUpToID != nil {
		sets = append(sets, "summary_up_to_id = ?")
		args = append(args, *patch.SummaryUpToID)
	}
	if patch.LastTurnID != nil {
		sets = append(sets, "last_turn_id = ?")
		args = append(args, *patch.LastTurnID)
	}
	if patch.WorkingStateJSON != nil {
		sets = append(sets, "working_state_json = ?")
		args = append(args, *patch.WorkingStateJSON)
	}
	return sets, args
}

// DeleteSession permanently deletes a session and all dependent messages, checkpoints, and audits.
func (s *SQLiteStore) DeleteSession(ctx context.Context, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return ErrEmptySessionID
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin delete session tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, stmt := range []string{
		`DELETE FROM tool_audit_log WHERE session_id = ?;`,
		`DELETE FROM checkpoints WHERE session_id = ?;`,
		`DELETE FROM messages WHERE session_id = ?;`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, sessionID); err != nil {
			return fmt.Errorf("failed to delete dependent rows for session %q: %w", sessionID, err)
		}
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE session_id = ?;`, sessionID)
	if err != nil {
		return fmt.Errorf("failed to delete session %q: %w", sessionID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrSessionNotFound
	}
	return tx.Commit()
}

// GetSessionHistoryAfter retrieves chronological messages with ID strictly greater than afterMessageID.
func (s *SQLiteStore) GetSessionHistoryAfter(ctx context.Context, sessionID string, afterMessageID int64, limit int) ([]ChatMessage, error) {
	if sessionID == "" {
		return nil, ErrEmptySessionID
	}
	if limit <= 0 {
		limit = 200
	}

	query := `
	SELECT id, session_id, turn_id, role, agent_name, content, COALESCE(tool_calls_json, '') AS tool_calls_json, COALESCE(attachments_json, '') AS attachments_json, created_at
	FROM messages
	WHERE session_id = ? AND id > ?
	ORDER BY id ASC
	LIMIT ?;
	`

	rows, err := s.db.QueryContext(ctx, query, sessionID, afterMessageID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query messages after id %d for session %q: %w", afterMessageID, sessionID, err)
	}
	defer rows.Close()

	var history []ChatMessage
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(
			&m.ID,
			&m.SessionID,
			&m.TurnID,
			&m.Role,
			&m.AgentName,
			&m.Content,
			&m.ToolCallsJSON,
			&m.AttachmentsJSON,
			&m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan chat message: %w", err)
		}
		history = append(history, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error for session %q: %w", sessionID, err)
	}
	return history, nil
}

// GetPendingCheckpointsBySession returns all pending HITL checkpoints for a session chronologically.
func (s *SQLiteStore) GetPendingCheckpointsBySession(ctx context.Context, sessionID string) ([]Checkpoint, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrEmptySessionID
	}

	query := `
	SELECT request_id, session_id, status, trigger_type, target_agent,
	       pending_tool_name, pending_tool_args, turn_state_json, created_at, updated_at
	FROM checkpoints
	WHERE session_id = ? AND status = ?
	ORDER BY created_at ASC;
	`

	rows, err := s.db.QueryContext(ctx, query, sessionID, string(CheckpointPendingApproval))
	if err != nil {
		return nil, fmt.Errorf("failed to query pending checkpoints for session %q: %w", sessionID, err)
	}
	defer rows.Close()

	var cps []Checkpoint
	for rows.Next() {
		var cp Checkpoint
		var statusStr, triggerStr string
		if err := rows.Scan(
			&cp.RequestID,
			&cp.SessionID,
			&statusStr,
			&triggerStr,
			&cp.TargetAgent,
			&cp.PendingToolName,
			&cp.PendingToolArgs,
			&cp.TurnStateJSON,
			&cp.CreatedAt,
			&cp.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan checkpoint: %w", err)
		}
		cp.Status = CheckpointStatus(statusStr)
		cp.TriggerType = gateway.TriggerType(triggerStr)
		cps = append(cps, cp)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("checkpoint rows iteration error: %w", err)
	}
	return cps, nil
}

// ForkSession clones an existing session's context and messages up to upToMessageID (or all if <= 0).
func (s *SQLiteStore) ForkSession(
	ctx context.Context,
	sourceSessionID, newSessionID, userID string,
	channel gateway.ClientType,
	upToMessageID int64,
) (*Session, error) {
	if strings.TrimSpace(sourceSessionID) == "" {
		return nil, ErrEmptySessionID
	}
	if strings.TrimSpace(newSessionID) == "" {
		newSessionID = fmt.Sprintf("sess_%s", uuid.New().String()[:8])
	}

	src, err := s.GetSession(ctx, sourceSessionID)
	if err != nil {
		return nil, err
	}

	if userID == "" {
		userID = src.UserID
	}
	if channel == "" {
		channel = src.Channel
	}

	title := src.Title
	if title != "" {
		title = title + " (Fork)"
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to begin fork session tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	msgs, err := selectMessagesForFork(ctx, tx, sourceSessionID, upToMessageID)
	if err != nil {
		return nil, err
	}

	forkSummary := src.Summary
	if upToMessageID > 0 && src.SummaryUpToID > 0 && upToMessageID < src.SummaryUpToID {
		forkSummary = ""
	}

	insertSess := `
	INSERT INTO sessions (
		session_id, user_id, channel, title, status, active_agent,
		summary, summary_up_to_id, last_turn_id, working_state_json, message_count,
		created_at, updated_at
	)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
	`
	if _, err := tx.ExecContext(ctx, insertSess,
		newSessionID, userID, string(channel), title, string(SessionStatusActive), src.ActiveAgent,
		forkSummary, 0, src.LastTurnID, src.WorkingStateJSON, len(msgs), now, now,
	); err != nil {
		return nil, fmt.Errorf("failed to insert forked session %q: %w", newSessionID, err)
	}

	forkSummaryUpToID, err := copyMessagesToSession(ctx, tx, newSessionID, msgs, src.SummaryUpToID)
	if err != nil {
		return nil, err
	}
	if forkSummary != "" && forkSummaryUpToID > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET summary_up_to_id = ? WHERE session_id = ?;`, forkSummaryUpToID, newSessionID); err != nil {
			return nil, fmt.Errorf("failed to set fork summary pointer: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit fork session %q: %w", newSessionID, err)
	}
	return s.GetSession(ctx, newSessionID)
}

func selectMessagesForFork(ctx context.Context, tx *sql.Tx, sourceSessionID string, upToMessageID int64) ([]ChatMessage, error) {
	query := `
	SELECT id, turn_id, role, agent_name, content, COALESCE(tool_calls_json, ''), COALESCE(attachments_json, ''), created_at
	FROM messages
	WHERE session_id = ?
	ORDER BY id ASC;
	`
	args := []any{sourceSessionID}
	if upToMessageID > 0 {
		query = `
		SELECT id, turn_id, role, agent_name, content, COALESCE(tool_calls_json, ''), COALESCE(attachments_json, ''), created_at
		FROM messages
		WHERE session_id = ? AND id <= ?
		ORDER BY id ASC;
		`
		args = append(args, upToMessageID)
	}

	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to read source messages for fork: %w", err)
	}
	defer rows.Close()

	var msgs []ChatMessage
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.ID, &m.TurnID, &m.Role, &m.AgentName, &m.Content, &m.ToolCallsJSON, &m.AttachmentsJSON, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan source message for fork: %w", err)
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

func copyMessagesToSession(ctx context.Context, tx *sql.Tx, targetSessionID string, msgs []ChatMessage, srcSummaryUpToID int64) (int64, error) {
	stmt := `
	INSERT INTO messages (session_id, turn_id, role, agent_name, content, tool_calls_json, attachments_json, created_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?);
	`
	var newSummaryUpToID int64
	for _, m := range msgs {
		res, err := tx.ExecContext(ctx, stmt, targetSessionID, m.TurnID, m.Role, m.AgentName, m.Content, m.ToolCallsJSON, m.AttachmentsJSON, m.CreatedAt)
		if err != nil {
			return 0, fmt.Errorf("failed to copy forked message: %w", err)
		}
		if srcSummaryUpToID > 0 && m.ID <= srcSummaryUpToID {
			if lastID, idErr := res.LastInsertId(); idErr == nil {
				newSummaryUpToID = lastID
			}
		}
	}
	return newSummaryUpToID, nil
}
