package gateway

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	// ErrSessionNotFound indicates the requested session does not exist.
	ErrSessionNotFound = errors.New("session not found")
	// ErrSessionManagementUnavailable indicates the downstream TurnHandler does not support session management.
	ErrSessionManagementUnavailable = errors.New("session management is not supported by the attached turn handler")
	// ErrInvalidSessionTitle indicates an empty or whitespace-only session title was provided.
	ErrInvalidSessionTitle = errors.New("session title cannot be empty")
	// ErrEmptySessionID indicates a required session identifier was omitted.
	ErrEmptySessionID = errors.New("session_id is required")
)

// SessionStatus represents the lifecycle state of a conversation session.
type SessionStatus string

const (
	SessionStatusActive   SessionStatus = "active"
	SessionStatusPaused   SessionStatus = "paused"
	SessionStatusArchived SessionStatus = "archived"
)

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

// SessionInfo summarizes a persistent conversation session for adapter rendering.
type SessionInfo struct {
	SessionID        string        `json:"session_id"`
	UserID           string        `json:"user_id"`
	Channel          ClientType    `json:"channel"`
	Title            string        `json:"title"`
	Status           SessionStatus `json:"status"`
	ActiveAgent      string        `json:"active_agent"`
	Summary          string        `json:"summary,omitempty"`
	LastTurnID       string        `json:"last_turn_id,omitempty"`
	MessageCount     int           `json:"message_count"`
	HasInFlightTurn  bool          `json:"has_in_flight_turn"`
	PendingApprovals int           `json:"pending_approvals"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// SessionMessage represents a historical message belonging to a session.
type SessionMessage struct {
	ID            int64     `json:"id,omitempty"`
	SessionID     string    `json:"session_id"`
	TurnID        string    `json:"turn_id"`
	Role          string    `json:"role"`
	AgentName     string    `json:"agent_name"`
	Content       string    `json:"content"`
	ToolCallsJSON string    `json:"tool_calls_json,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// PendingCheckpointInfo describes a paused HITL approval awaiting user decision in a session.
type PendingCheckpointInfo struct {
	RequestID       string    `json:"request_id"`
	SessionID       string    `json:"session_id"`
	TargetAgent     string    `json:"target_agent"`
	PendingToolName string    `json:"pending_tool_name"`
	PendingToolArgs string    `json:"pending_tool_args"`
	IsLiveInMemory  bool      `json:"is_live_in_memory"`
	CreatedAt       time.Time `json:"created_at"`
}

// SessionDetail bundles complete session metadata, preserved context, history, and pending approvals.
type SessionDetail struct {
	Session            SessionInfo             `json:"session"`
	History            []SessionMessage        `json:"history"`
	WorkingState       SessionWorkingState     `json:"working_state"`
	PendingCheckpoints []PendingCheckpointInfo `json:"pending_checkpoints,omitempty"`
}

// SessionSwitchResult provides adapters with full hydrated state to seamlessly continue a switched session.
type SessionSwitchResult struct {
	PreviousSessionID  string                  `json:"previous_session_id,omitempty"`
	Session            SessionInfo             `json:"session"`
	History            []SessionMessage        `json:"history"`
	WorkingState       SessionWorkingState     `json:"working_state"`
	PendingCheckpoints []PendingCheckpointInfo `json:"pending_checkpoints,omitempty"`
	ResumedFromTurnID  string                  `json:"resumed_from_turn_id,omitempty"`
	ActiveAgent        string                  `json:"active_agent"`
}

// CreateSessionRequest specifies parameters to initialize a new persistent session.
type CreateSessionRequest struct {
	SessionID    string               `json:"session_id,omitempty"`
	UserID       string               `json:"user_id,omitempty"`
	Channel      ClientType           `json:"channel,omitempty"`
	Title        string               `json:"title,omitempty"`
	ActiveAgent  string               `json:"active_agent,omitempty"`
	WorkingState *SessionWorkingState `json:"working_state,omitempty"`
}

// SwitchSessionRequest configures switching the active foreground session and hydrating its context.
type SwitchSessionRequest struct {
	SessionID       string     `json:"session_id"`
	UserID          string     `json:"user_id,omitempty"`
	Channel         ClientType `json:"channel,omitempty"`
	HistoryLimit    int        `json:"history_limit,omitempty"`
	CreateIfMissing bool       `json:"create_if_missing,omitempty"`
	RestoreArchived bool       `json:"restore_archived,omitempty"`
}

// SessionListFilter restricts which sessions are returned by ListSessions.
type SessionListFilter struct {
	UserID          string        `json:"user_id,omitempty"`
	Channel         ClientType    `json:"channel,omitempty"`
	Status          SessionStatus `json:"status,omitempty"`
	Query           string        `json:"query,omitempty"`
	IncludeArchived bool          `json:"include_archived,omitempty"`
	Limit           int           `json:"limit,omitempty"`
	Offset          int           `json:"offset,omitempty"`
}

// ForkSessionRequest specifies parameters for branching a new session from an existing one.
type ForkSessionRequest struct {
	SourceSessionID string     `json:"source_session_id"`
	NewSessionID    string     `json:"new_session_id,omitempty"`
	UserID          string     `json:"user_id,omitempty"`
	Channel         ClientType `json:"channel,omitempty"`
	UpToMessageID   int64      `json:"up_to_message_id,omitempty"`
}

// SessionStateUpdate specifies partial updates to a session's preserved state.
type SessionStateUpdate struct {
	Title        *string              `json:"title,omitempty"`
	Status       *SessionStatus       `json:"status,omitempty"`
	ActiveAgent  *string              `json:"active_agent,omitempty"`
	WorkingState *SessionWorkingState `json:"working_state,omitempty"`
	Summary      *string              `json:"summary,omitempty"`
}

// SessionSwitchHook is invoked whenever the Gateway foreground active session changes.
type SessionSwitchHook func(previousSessionID, nextSessionID string)

// SessionProvider is an optional Layer 2 capability interface implemented by Orchestrator Host.
type SessionProvider interface {
	CreateSession(ctx context.Context, req CreateSessionRequest) (*SessionInfo, error)
	GetSession(ctx context.Context, sessionID string, historyLimit int) (*SessionDetail, error)
	ListSessions(ctx context.Context, filter SessionListFilter) ([]SessionInfo, error)
	SwitchSession(ctx context.Context, req SwitchSessionRequest) (*SessionSwitchResult, error)
	ResumeLatestSession(ctx context.Context, userID string, channel ClientType, historyLimit int) (*SessionSwitchResult, error)
	RenameSession(ctx context.Context, sessionID, title string) (*SessionInfo, error)
	ArchiveSession(ctx context.Context, sessionID string) error
	DeleteSession(ctx context.Context, sessionID string) error
	ForkSession(ctx context.Context, req ForkSessionRequest) (*SessionInfo, error)
	SaveSessionState(ctx context.Context, sessionID string, update SessionStateUpdate) (*SessionInfo, error)
	GetSessionHistory(ctx context.Context, sessionID string, limit int) ([]SessionMessage, error)
	GetPendingCheckpoints(ctx context.Context, sessionID string) ([]PendingCheckpointInfo, error)
	ResumeCheckpoint(ctx context.Context, requestID string, approved bool, feedback string, eventCh chan<- OutboundEvent) error
}

func (g *Gateway) sessionProvider() (SessionProvider, bool) {
	if g.handler == nil {
		return nil, false
	}
	sp, ok := g.handler.(SessionProvider)
	return sp, ok
}

// RegisterSessionSwitchHook registers a callback invoked when the foreground session switches.
func (g *Gateway) RegisterSessionSwitchHook(id string, hook SessionSwitchHook) {
	if id == "" || hook == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.switchHooks == nil {
		g.switchHooks = make(map[string]SessionSwitchHook)
	}
	g.switchHooks[id] = hook
}

// UnregisterSessionSwitchHook removes a previously registered session switch callback.
func (g *Gateway) UnregisterSessionSwitchHook(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.switchHooks, id)
}

// IsSessionBusy reports whether the specified session currently has an active or queued turn.
func (g *Gateway) IsSessionBusy(sessionID string) bool {
	if g.queue == nil {
		return false
	}
	return g.queue.IsSessionBusy(sessionID)
}

// CreateSession creates a new persistent session and optionally switches foreground focus to it.
func (g *Gateway) CreateSession(ctx context.Context, req CreateSessionRequest) (*SessionInfo, error) {
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}
	info, err := sp.CreateSession(ctx, req)
	if err != nil {
		return nil, err
	}
	if cleanAgent, normErr := normalizeAgentTarget(info.ActiveAgent); normErr == nil {
		g.setCachedActiveAgent(info.SessionID, cleanAgent)
	}
	info.HasInFlightTurn = g.IsSessionBusy(info.SessionID)
	return info, nil
}

// ListSessions lists persistent sessions matching filter, enriched with live in-flight turn status.
func (g *Gateway) ListSessions(ctx context.Context, filter SessionListFilter) ([]SessionInfo, error) {
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}
	list, err := sp.ListSessions(ctx, filter)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].HasInFlightTurn = g.IsSessionBusy(list[i].SessionID)
	}
	return list, nil
}

// GetSession retrieves full session metadata, working state, message history, and pending approvals.
func (g *Gateway) GetSession(ctx context.Context, sessionID string, historyLimit int) (*SessionDetail, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrEmptySessionID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}
	detail, err := sp.GetSession(ctx, sessionID, historyLimit)
	if err != nil {
		return nil, err
	}
	detail.Session.HasInFlightTurn = g.IsSessionBusy(detail.Session.SessionID)
	return detail, nil
}

// GetSessionHistory retrieves chronological messages for a session.
func (g *Gateway) GetSessionHistory(ctx context.Context, sessionID string, limit int) ([]SessionMessage, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrEmptySessionID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}
	return sp.GetSessionHistory(ctx, sessionID, limit)
}

// SwitchSession switches the active foreground session, preserves and restores context/agent targeting,
// and returns hydrated state so adapters can continue from the exact same point.
func (g *Gateway) SwitchSession(ctx context.Context, req SwitchSessionRequest) (*SessionSwitchResult, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return nil, ErrEmptySessionID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}

	result, err := sp.SwitchSession(ctx, req)
	if err != nil {
		return nil, err
	}
	return g.finalizeSessionSwitch(result), nil
}

// ResumeLatestSession resolves the most recent non-archived session for a user and channel and switches to it.
func (g *Gateway) ResumeLatestSession(ctx context.Context, userID string, channel ClientType, historyLimit int) (*SessionSwitchResult, error) {
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}

	result, err := sp.ResumeLatestSession(ctx, userID, channel, historyLimit)
	if err != nil {
		return nil, err
	}
	return g.finalizeSessionSwitch(result), nil
}

func (g *Gateway) finalizeSessionSwitch(result *SessionSwitchResult) *SessionSwitchResult {
	prevSession := g.GetActiveSession()
	nextSession := result.Session.SessionID

	g.SetActiveSession(nextSession)
	if cleanAgent, err := normalizeAgentTarget(result.ActiveAgent); err == nil {
		g.setCachedActiveAgent(nextSession, cleanAgent)
	}

	result.PreviousSessionID = prevSession
	result.Session.HasInFlightTurn = g.IsSessionBusy(nextSession)

	if prevSession != nextSession {
		g.notifySessionSwitchHooks(prevSession, nextSession)
	}
	return result
}

func (g *Gateway) notifySessionSwitchHooks(prevSessionID, nextSessionID string) {
	g.mu.RLock()
	hooks := make([]SessionSwitchHook, 0, len(g.switchHooks))
	for _, fn := range g.switchHooks {
		hooks = append(hooks, fn)
	}
	g.mu.RUnlock()

	for _, fn := range hooks {
		fn(prevSessionID, nextSessionID)
	}
}

// RenameSession assigns a human-readable title to a persistent session.
func (g *Gateway) RenameSession(ctx context.Context, sessionID, title string) (*SessionInfo, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrEmptySessionID
	}
	if strings.TrimSpace(title) == "" {
		return nil, ErrInvalidSessionTitle
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}
	info, err := sp.RenameSession(ctx, sessionID, strings.TrimSpace(title))
	if err != nil {
		return nil, err
	}
	info.HasInFlightTurn = g.IsSessionBusy(info.SessionID)
	return info, nil
}

// ArchiveSession marks a session as archived so it stays preserved but excluded from default active lists.
func (g *Gateway) ArchiveSession(ctx context.Context, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return ErrEmptySessionID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return ErrSessionManagementUnavailable
	}
	if err := sp.ArchiveSession(ctx, sessionID); err != nil {
		return err
	}
	g.clearActiveSessionIfMatch(sessionID)
	return nil
}

// DeleteSession permanently removes a session and all of its stored history and checkpoints.
func (g *Gateway) DeleteSession(ctx context.Context, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return ErrEmptySessionID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return ErrSessionManagementUnavailable
	}
	if err := sp.DeleteSession(ctx, sessionID); err != nil {
		return err
	}
	g.mu.Lock()
	delete(g.activeAgents, sessionID)
	if g.activeSession == sessionID {
		g.activeSession = ""
	}
	g.mu.Unlock()
	return nil
}

func (g *Gateway) clearActiveSessionIfMatch(sessionID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.activeSession == sessionID {
		g.activeSession = ""
	}
}

// ForkSession clones an existing session's preserved state and history (optionally up to a specific message) into a new session.
func (g *Gateway) ForkSession(ctx context.Context, req ForkSessionRequest) (*SessionInfo, error) {
	if strings.TrimSpace(req.SourceSessionID) == "" {
		return nil, ErrEmptySessionID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}
	info, err := sp.ForkSession(ctx, req)
	if err != nil {
		return nil, err
	}
	if cleanAgent, normErr := normalizeAgentTarget(info.ActiveAgent); normErr == nil {
		g.setCachedActiveAgent(info.SessionID, cleanAgent)
	}
	info.HasInFlightTurn = g.IsSessionBusy(info.SessionID)
	return info, nil
}

// SaveSessionState persists updated working state, summary, status, or active agent for a session.
func (g *Gateway) SaveSessionState(ctx context.Context, sessionID string, update SessionStateUpdate) (*SessionInfo, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrEmptySessionID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}
	info, err := sp.SaveSessionState(ctx, sessionID, update)
	if err != nil {
		return nil, err
	}
	if update.ActiveAgent != nil {
		if cleanAgent, normErr := normalizeAgentTarget(*update.ActiveAgent); normErr == nil {
			g.setCachedActiveAgent(sessionID, cleanAgent)
		}
	}
	info.HasInFlightTurn = g.IsSessionBusy(info.SessionID)
	return info, nil
}

// GetPendingCheckpoints lists unresolved HITL approvals waiting on a session.
func (g *Gateway) GetPendingCheckpoints(ctx context.Context, sessionID string) ([]PendingCheckpointInfo, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, ErrEmptySessionID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}
	return sp.GetPendingCheckpoints(ctx, sessionID)
}

// ResumeCheckpoint approves or denies a paused checkpoint (in-memory or persisted across restarts/switches)
// and streams resumed execution events through the gateway observer hub.
func (g *Gateway) ResumeCheckpoint(ctx context.Context, requestID string, approved bool, feedback string) (<-chan OutboundEvent, error) {
	if strings.TrimSpace(requestID) == "" {
		return nil, ErrEmptyRequestID
	}
	sp, ok := g.sessionProvider()
	if !ok {
		return nil, ErrSessionManagementUnavailable
	}

	clientEventCh := make(chan OutboundEvent, 64)
	go g.streamCheckpointResume(ctx, sp, requestID, approved, feedback, clientEventCh)
	return clientEventCh, nil
}

func (g *Gateway) streamCheckpointResume(
	ctx context.Context,
	sp SessionProvider,
	requestID string,
	approved bool,
	feedback string,
	clientEventCh chan OutboundEvent,
) {
	defer close(clientEventCh)

	internalCh := make(chan OutboundEvent, 64)
	go func() {
		defer close(internalCh)
		if err := sp.ResumeCheckpoint(ctx, requestID, approved, feedback, internalCh); err != nil {
			internalCh <- OutboundEvent{
				Type:      EventTurnError,
				Phase:     PhaseFailed,
				AgentName: "Orchestrator",
				Timestamp: time.Now().UTC(),
				Error:     err.Error(),
			}
		}
	}()

	for ev := range internalCh {
		if ev.Timestamp.IsZero() {
			ev.Timestamp = time.Now().UTC()
		}
		g.hub.ProcessEvent(ctx, ev)
		clientEventCh <- ev
	}
}
