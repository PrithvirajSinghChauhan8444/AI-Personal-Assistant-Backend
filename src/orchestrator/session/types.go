package session

import (
	"time"

	"assistant/src/gateway"
)

// SessionStatus represents the lifecycle state of a conversation session.
type SessionStatus string

const (
	SessionStatusActive   SessionStatus = "active"
	SessionStatusPaused   SessionStatus = "paused"
	SessionStatusArchived SessionStatus = "archived"
)

// Session represents a persistent conversation thread with preserved context metadata.
type Session struct {
	SessionID        string             `json:"session_id"`
	UserID           string             `json:"user_id"`
	Channel          gateway.ClientType `json:"channel"`
	Title            string             `json:"title,omitempty"`
	Status           SessionStatus      `json:"status"`
	ActiveAgent      string             `json:"active_agent,omitempty"`
	Summary          string             `json:"summary,omitempty"`
	SummaryUpToID    int64              `json:"summary_up_to_id,omitempty"`
	LastTurnID       string             `json:"last_turn_id,omitempty"`
	WorkingStateJSON string             `json:"working_state_json,omitempty"`
	MessageCount     int                `json:"message_count"`
	CreatedAt        time.Time          `json:"created_at"`
	UpdatedAt        time.Time          `json:"updated_at"`
}

// SessionWorkingState captures structured working context preserved across session switches.
type SessionWorkingState struct {
	WorkingDir      string            `json:"working_dir,omitempty"`
	ActiveGoal      string            `json:"active_goal,omitempty"`
	KeyDecisions    []string          `json:"key_decisions,omitempty"`
	OpenTasks       []string          `json:"open_tasks,omitempty"`
	RecentArtifacts []string          `json:"recent_artifacts,omitempty"`
	Metadata        map[string]string `json:"metadata,omitempty"`
	UpdatedAt       time.Time         `json:"updated_at,omitempty"`
}

// SessionFilter controls session listing and search queries.
type SessionFilter struct {
	UserID          string
	Channel         gateway.ClientType
	Status          SessionStatus
	Query           string
	IncludeArchived bool
	Limit           int
	Offset          int
}

// SessionPatch applies partial updates to a persisted session record.
type SessionPatch struct {
	Title            *string
	Status           *SessionStatus
	ActiveAgent      *string
	Summary          *string
	SummaryUpToID    *int64
	LastTurnID       *string
	WorkingStateJSON *string
}

// ChatMessage represents a single message recorded in the turn history.
type ChatMessage struct {
	ID              int64     `json:"id,omitempty"`
	SessionID       string    `json:"session_id"`
	TurnID          string    `json:"turn_id"`
	Role            string    `json:"role"`           // "user", "assistant", "system", "tool"
	AgentName       string    `json:"agent_name"`     // e.g. "manager", "system", "browser"
	Content         string    `json:"content"`
	ToolCallsJSON   string    `json:"tool_calls_json,omitempty"`
	AttachmentsJSON string    `json:"attachments_json,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// CheckpointStatus represents the approval state of a paused turn.
type CheckpointStatus string

const (
	CheckpointPendingApproval CheckpointStatus = "PENDING_APPROVAL"
	CheckpointResumed         CheckpointStatus = "RESUMED"
	CheckpointCancelled       CheckpointStatus = "CANCELLED"
)

// Checkpoint represents serialized turn state paused for human-in-the-loop review.
type Checkpoint struct {
	RequestID       string              `json:"request_id"`
	SessionID       string              `json:"session_id"`
	Status          CheckpointStatus    `json:"status"`
	TriggerType     gateway.TriggerType `json:"trigger_type"`
	TargetAgent     string              `json:"target_agent"`
	PendingToolName string              `json:"pending_tool_name"`
	PendingToolArgs string              `json:"pending_tool_args"`
	TurnStateJSON   string              `json:"turn_state_json"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
}

// ToolAuditEntry records a security and execution telemetry trail for every tool invocation.
type ToolAuditEntry struct {
	ID         int64     `json:"id,omitempty"`
	SessionID  string    `json:"session_id"`
	TurnID     string    `json:"turn_id"`
	ToolName   string    `json:"tool_name"`
	RiskLevel  string    `json:"risk_level"`
	Status     string    `json:"status"` // "SUCCESS", "FAILED", "HITL_APPROVED", "HITL_REJECTED"
	DurationMs int64     `json:"duration_ms"`
	CreatedAt  time.Time `json:"created_at"`
}

// ActiveState encapsulates the loaded session and relevant historical context for a turn.
type ActiveState struct {
	SessionID   string
	UserID      string
	Channel     gateway.ClientType
	Trigger     gateway.TriggerType
	AllowedCaps []string
	History     []ChatMessage
}
