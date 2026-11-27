package session

import (
	"context"

	"assistant/src/gateway"
)

// Store defines the persistence contract required by the Layer 2 Orchestrator.
type Store interface {
	// GetOrCreateSession retrieves an existing session or inserts a newly initialized record.
	GetOrCreateSession(ctx context.Context, sessionID, userID string, channel gateway.ClientType) (*Session, error)

	// GetSession retrieves a session by ID, returning ErrSessionNotFound if absent.
	GetSession(ctx context.Context, sessionID string) (*Session, error)

	// ListSessions returns sessions matching the given filter ordered by most recently updated.
	ListSessions(ctx context.Context, filter SessionFilter) ([]Session, error)

	// UpdateSession applies a partial metadata/context patch to an existing session.
	UpdateSession(ctx context.Context, sessionID string, patch SessionPatch) (*Session, error)

	// DeleteSession permanently removes a session and its associated messages, checkpoints, and audits.
	DeleteSession(ctx context.Context, sessionID string) error

	// ForkSession duplicates a session and its messages (up to upToMessageID, or all if <= 0) into a new session.
	ForkSession(ctx context.Context, sourceSessionID, newSessionID, userID string, channel gateway.ClientType, upToMessageID int64) (*Session, error)

	// AppendMessage appends a conversational turn message into the persistent timeline.
	AppendMessage(ctx context.Context, msg ChatMessage) error

	// GetSessionHistory retrieves up to `limit` chronologically ordered messages for the session.
	GetSessionHistory(ctx context.Context, sessionID string, limit int) ([]ChatMessage, error)

	// GetSessionHistoryAfter retrieves chronologically ordered messages with ID strictly greater than afterMessageID.
	GetSessionHistoryAfter(ctx context.Context, sessionID string, afterMessageID int64, limit int) ([]ChatMessage, error)

	// GetLatestSessionForUser retrieves the most recently updated non-archived session for a given user and channel.
	GetLatestSessionForUser(ctx context.Context, userID string, channel gateway.ClientType) (*Session, error)

	// SaveCheckpoint records a suspended turn awaiting human-in-the-loop approval.
	SaveCheckpoint(ctx context.Context, cp Checkpoint) error

	// GetCheckpoint retrieves an existing checkpoint by its unique approval RequestID.
	GetCheckpoint(ctx context.Context, requestID string) (*Checkpoint, error)

	// GetPendingCheckpointsBySession retrieves all pending HITL checkpoints for a session chronologically.
	GetPendingCheckpointsBySession(ctx context.Context, sessionID string) ([]Checkpoint, error)

	// UpdateCheckpointStatus transitions the state of a checkpoint (e.g. RESUMED, CANCELLED).
	UpdateCheckpointStatus(ctx context.Context, requestID string, status CheckpointStatus) error

	// RecordToolAudit logs security telemetry for an executed or evaluated tool action.
	RecordToolAudit(ctx context.Context, entry ToolAuditEntry) error

	// Close flushes open database connections.
	Close() error
}
