package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"assistant/src/gateway"
	"assistant/src/orchestrator/session"
)

var _ gateway.SessionProvider = (*Host)(nil)

// CreateSession initializes a persistent session with optional title, agent target, and initial working state.
func (h *Host) CreateSession(ctx context.Context, req gateway.CreateSessionRequest) (*gateway.SessionInfo, error) {
	sess, err := h.store.GetOrCreateSession(ctx, req.SessionID, req.UserID, req.Channel)
	if err != nil {
		return nil, translateSessionErr(err)
	}

	patch := buildCreateSessionPatch(req)
	if patch != nil {
		updated, updErr := h.store.UpdateSession(ctx, sess.SessionID, *patch)
		if updErr != nil {
			return nil, translateSessionErr(updErr)
		}
		sess = updated
	}

	info := toGatewaySessionInfo(sess, 0)
	return &info, nil
}

func buildCreateSessionPatch(req gateway.CreateSessionRequest) *session.SessionPatch {
	var patch session.SessionPatch
	changed := false

	if title := strings.TrimSpace(req.Title); title != "" {
		patch.Title = &title
		changed = true
	}
	if agent := strings.TrimSpace(req.ActiveAgent); agent != "" {
		patch.ActiveAgent = &agent
		changed = true
	}
	if req.WorkingState != nil {
		wsJSON := encodeWorkingState(fromGatewayWorkingState(*req.WorkingState))
		patch.WorkingStateJSON = &wsJSON
		changed = true
	}
	if !changed {
		return nil
	}
	return &patch
}

// GetSession retrieves complete session metadata, preserved working state, history, and pending HITL approvals.
func (h *Host) GetSession(ctx context.Context, sessionID string, historyLimit int) (*gateway.SessionDetail, error) {
	sess, err := h.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, translateSessionErr(err)
	}
	return h.buildSessionDetail(ctx, sess, historyLimit)
}

// ListSessions returns sessions matching filter enriched with pending HITL approval counts.
func (h *Host) ListSessions(ctx context.Context, filter gateway.SessionListFilter) ([]gateway.SessionInfo, error) {
	sessList, err := h.store.ListSessions(ctx, session.SessionFilter{
		UserID:          filter.UserID,
		Channel:         filter.Channel,
		Status:          session.SessionStatus(filter.Status),
		Query:           filter.Query,
		IncludeArchived: filter.IncludeArchived,
		Limit:           filter.Limit,
		Offset:          filter.Offset,
	})
	if err != nil {
		return nil, translateSessionErr(err)
	}

	out := make([]gateway.SessionInfo, 0, len(sessList))
	for i := range sessList {
		cps, _ := h.store.GetPendingCheckpointsBySession(ctx, sessList[i].SessionID)
		out = append(out, toGatewaySessionInfo(&sessList[i], len(cps)))
	}
	return out, nil
}

// SwitchSession loads and hydrates an existing session (or creates one if requested) so execution
// continues seamlessly from the exact same point with preserved context, agent focus, and pending approvals.
func (h *Host) SwitchSession(ctx context.Context, req gateway.SwitchSessionRequest) (*gateway.SessionSwitchResult, error) {
	sess, err := h.resolveSessionForSwitch(ctx, req)
	if err != nil {
		return nil, err
	}
	return h.hydrateSwitchResult(ctx, sess, req.HistoryLimit)
}

// ResumeLatestSession resolves the user's most recent non-archived session on a channel and hydrates it.
func (h *Host) ResumeLatestSession(
	ctx context.Context,
	userID string,
	channel gateway.ClientType,
	historyLimit int,
) (*gateway.SessionSwitchResult, error) {
	if userID == "" {
		userID = "local:user"
	}
	if channel == "" {
		channel = gateway.ClientTypeCLI
	}

	sess, err := h.store.GetLatestSessionForUser(ctx, userID, channel)
	if err != nil {
		return nil, translateSessionErr(err)
	}
	if sess == nil {
		return nil, gateway.ErrSessionNotFound
	}
	return h.hydrateSwitchResult(ctx, sess, historyLimit)
}

func (h *Host) resolveSessionForSwitch(ctx context.Context, req gateway.SwitchSessionRequest) (*session.Session, error) {
	sess, err := h.store.GetSession(ctx, req.SessionID)
	if errors.Is(err, session.ErrSessionNotFound) && req.CreateIfMissing {
		sess, err = h.store.GetOrCreateSession(ctx, req.SessionID, req.UserID, req.Channel)
	}
	if err != nil {
		return nil, translateSessionErr(err)
	}

	if sess.Status == session.SessionStatusArchived {
		if !req.RestoreArchived {
			return nil, fmt.Errorf("session %q is archived", req.SessionID)
		}
		active := session.SessionStatusActive
		sess, err = h.store.UpdateSession(ctx, sess.SessionID, session.SessionPatch{Status: &active})
		if err != nil {
			return nil, translateSessionErr(err)
		}
	}
	return sess, nil
}

func (h *Host) hydrateSwitchResult(ctx context.Context, sess *session.Session, historyLimit int) (*gateway.SessionSwitchResult, error) {
	if compacted, err := compactHistoryIfNeeded(ctx, h.store, sess); err == nil && compacted != nil {
		sess = compacted
	}

	detail, err := h.buildSessionDetail(ctx, sess, historyLimit)
	if err != nil {
		return nil, err
	}

	resumedTurnID := sess.LastTurnID
	if resumedTurnID == "" && len(detail.History) > 0 {
		resumedTurnID = detail.History[len(detail.History)-1].TurnID
	}

	activeAgent := sess.ActiveAgent
	if activeAgent == "" {
		activeAgent = "auto"
	}

	return &gateway.SessionSwitchResult{
		Session:            detail.Session,
		History:            detail.History,
		WorkingState:       detail.WorkingState,
		PendingCheckpoints: detail.PendingCheckpoints,
		ResumedFromTurnID:  resumedTurnID,
		ActiveAgent:        activeAgent,
	}, nil
}

func (h *Host) buildSessionDetail(ctx context.Context, sess *session.Session, historyLimit int) (*gateway.SessionDetail, error) {
	if historyLimit <= 0 {
		historyLimit = defaultHistoryWindow
	}
	history, err := h.store.GetSessionHistory(ctx, sess.SessionID, historyLimit)
	if err != nil {
		return nil, translateSessionErr(err)
	}
	cps, err := h.store.GetPendingCheckpointsBySession(ctx, sess.SessionID)
	if err != nil {
		return nil, translateSessionErr(err)
	}

	gwCheckpoints := h.toGatewayCheckpoints(cps)
	return &gateway.SessionDetail{
		Session:            toGatewaySessionInfo(sess, len(gwCheckpoints)),
		History:            toGatewayMessages(history),
		WorkingState:       toGatewayWorkingState(parseWorkingState(sess.WorkingStateJSON)),
		PendingCheckpoints: gwCheckpoints,
	}, nil
}

// RenameSession updates a session's human-readable title.
func (h *Host) RenameSession(ctx context.Context, sessionID, title string) (*gateway.SessionInfo, error) {
	clean := strings.TrimSpace(title)
	if clean == "" {
		return nil, gateway.ErrInvalidSessionTitle
	}
	updated, err := h.store.UpdateSession(ctx, sessionID, session.SessionPatch{Title: &clean})
	if err != nil {
		return nil, translateSessionErr(err)
	}
	cps, _ := h.store.GetPendingCheckpointsBySession(ctx, updated.SessionID)
	info := toGatewaySessionInfo(updated, len(cps))
	return &info, nil
}

// ArchiveSession marks a session as archived while preserving all stored history and state.
func (h *Host) ArchiveSession(ctx context.Context, sessionID string) error {
	archived := session.SessionStatusArchived
	_, err := h.store.UpdateSession(ctx, sessionID, session.SessionPatch{Status: &archived})
	return translateSessionErr(err)
}

// DeleteSession permanently deletes a session and its associated records.
func (h *Host) DeleteSession(ctx context.Context, sessionID string) error {
	return translateSessionErr(h.store.DeleteSession(ctx, sessionID))
}

// ForkSession clones an existing session's preserved context and history into a new session.
func (h *Host) ForkSession(ctx context.Context, req gateway.ForkSessionRequest) (*gateway.SessionInfo, error) {
	forked, err := h.store.ForkSession(ctx, req.SourceSessionID, req.NewSessionID, req.UserID, req.Channel, req.UpToMessageID)
	if err != nil {
		return nil, translateSessionErr(err)
	}
	info := toGatewaySessionInfo(forked, 0)
	return &info, nil
}

// SaveSessionState persists partial updates to a session's working context, summary, status, or active agent.
func (h *Host) SaveSessionState(ctx context.Context, sessionID string, update gateway.SessionStateUpdate) (*gateway.SessionInfo, error) {
	existing, err := h.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, translateSessionErr(err)
	}

	patch := buildStateUpdatePatch(existing, update)
	updated, err := h.store.UpdateSession(ctx, sessionID, patch)
	if err != nil {
		return nil, translateSessionErr(err)
	}
	cps, _ := h.store.GetPendingCheckpointsBySession(ctx, updated.SessionID)
	info := toGatewaySessionInfo(updated, len(cps))
	return &info, nil
}

func buildStateUpdatePatch(existing *session.Session, update gateway.SessionStateUpdate) session.SessionPatch {
	var patch session.SessionPatch
	if update.Title != nil {
		clean := strings.TrimSpace(*update.Title)
		patch.Title = &clean
	}
	if update.Status != nil {
		status := session.SessionStatus(*update.Status)
		patch.Status = &status
	}
	if update.ActiveAgent != nil {
		agent := strings.TrimSpace(*update.ActiveAgent)
		patch.ActiveAgent = &agent
	}
	if update.Summary != nil {
		summary := *update.Summary
		patch.Summary = &summary
	}
	if update.WorkingState != nil {
		current := parseWorkingState(existing.WorkingStateJSON)
		merged := mergeWorkingState(current, fromGatewayWorkingState(*update.WorkingState))
		wsJSON := encodeWorkingState(merged)
		patch.WorkingStateJSON = &wsJSON
	}
	return patch
}

// GetSessionHistory retrieves chronological messages for a session.
func (h *Host) GetSessionHistory(ctx context.Context, sessionID string, limit int) ([]gateway.SessionMessage, error) {
	if _, err := h.store.GetSession(ctx, sessionID); err != nil {
		return nil, translateSessionErr(err)
	}
	msgs, err := h.store.GetSessionHistory(ctx, sessionID, limit)
	if err != nil {
		return nil, translateSessionErr(err)
	}
	return toGatewayMessages(msgs), nil
}

// GetPendingCheckpoints lists unresolved HITL checkpoints for a session, indicating live channel presence.
func (h *Host) GetPendingCheckpoints(ctx context.Context, sessionID string) ([]gateway.PendingCheckpointInfo, error) {
	if _, err := h.store.GetSession(ctx, sessionID); err != nil {
		return nil, translateSessionErr(err)
	}
	cps, err := h.store.GetPendingCheckpointsBySession(ctx, sessionID)
	if err != nil {
		return nil, translateSessionErr(err)
	}
	return h.toGatewayCheckpoints(cps), nil
}

// ResumeCheckpoint resumes a paused HITL checkpoint and streams outbound events onto eventCh.
func (h *Host) ResumeCheckpoint(
	ctx context.Context,
	requestID string,
	approved bool,
	feedback string,
	eventCh chan<- gateway.OutboundEvent,
) error {
	return h.ResumeFromCheckpoint(ctx, requestID, approved, feedback, eventCh)
}

func (h *Host) toGatewayCheckpoints(cps []session.Checkpoint) []gateway.PendingCheckpointInfo {
	out := make([]gateway.PendingCheckpointInfo, 0, len(cps))
	for _, cp := range cps {
		_, isLive := h.pendingHITL.Load(cp.RequestID)
		out = append(out, gateway.PendingCheckpointInfo{
			RequestID:       cp.RequestID,
			SessionID:       cp.SessionID,
			TargetAgent:     cp.TargetAgent,
			PendingToolName: cp.PendingToolName,
			PendingToolArgs: cp.PendingToolArgs,
			IsLiveInMemory:  isLive,
			CreatedAt:       cp.CreatedAt,
		})
	}
	return out
}

func toGatewaySessionInfo(sess *session.Session, pendingApprovals int) gateway.SessionInfo {
	activeAgent := sess.ActiveAgent
	if activeAgent == "" {
		activeAgent = "auto"
	}
	status := gateway.SessionStatus(sess.Status)
	if status == "" {
		status = gateway.SessionStatusActive
	}
	return gateway.SessionInfo{
		SessionID:        sess.SessionID,
		UserID:           sess.UserID,
		Channel:          sess.Channel,
		Title:            sess.Title,
		Status:           status,
		ActiveAgent:      activeAgent,
		Summary:          sess.Summary,
		LastTurnID:       sess.LastTurnID,
		MessageCount:     sess.MessageCount,
		PendingApprovals: pendingApprovals,
		CreatedAt:        sess.CreatedAt,
		UpdatedAt:        sess.UpdatedAt,
	}
}

func toGatewayMessages(msgs []session.ChatMessage) []gateway.SessionMessage {
	out := make([]gateway.SessionMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, gateway.SessionMessage{
			ID:            m.ID,
			SessionID:     m.SessionID,
			TurnID:        m.TurnID,
			Role:          m.Role,
			AgentName:     m.AgentName,
			Content:       m.Content,
			ToolCallsJSON: m.ToolCallsJSON,
			CreatedAt:     m.CreatedAt,
		})
	}
	return out
}

func toGatewayWorkingState(ws session.SessionWorkingState) gateway.SessionWorkingState {
	return gateway.SessionWorkingState{
		WorkingDir:      ws.WorkingDir,
		ActiveGoal:      ws.ActiveGoal,
		KeyDecisions:    append([]string(nil), ws.KeyDecisions...),
		OpenTasks:       append([]string(nil), ws.OpenTasks...),
		RecentArtifacts: append([]string(nil), ws.RecentArtifacts...),
		Metadata:        cloneStringMap(ws.Metadata),
		UpdatedAt:       ws.UpdatedAt,
	}
}

func fromGatewayWorkingState(ws gateway.SessionWorkingState) session.SessionWorkingState {
	return session.SessionWorkingState{
		WorkingDir:      ws.WorkingDir,
		ActiveGoal:      ws.ActiveGoal,
		KeyDecisions:    append([]string(nil), ws.KeyDecisions...),
		OpenTasks:       append([]string(nil), ws.OpenTasks...),
		RecentArtifacts: append([]string(nil), ws.RecentArtifacts...),
		Metadata:        cloneStringMap(ws.Metadata),
		UpdatedAt:       ws.UpdatedAt,
	}
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func translateSessionErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, session.ErrSessionNotFound):
		return fmt.Errorf("%w: %v", gateway.ErrSessionNotFound, err)
	case errors.Is(err, session.ErrEmptySessionID):
		return fmt.Errorf("%w: %v", gateway.ErrEmptySessionID, err)
	case errors.Is(err, session.ErrInvalidSessionTitle):
		return fmt.Errorf("%w: %v", gateway.ErrInvalidSessionTitle, err)
	default:
		return err
	}
}
