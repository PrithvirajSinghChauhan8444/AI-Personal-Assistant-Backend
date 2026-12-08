package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"assistant/src/gateway"
	"assistant/src/orchestrator/controller"
	"assistant/src/orchestrator/safety"
	"assistant/src/orchestrator/session"

	"github.com/google/uuid"
)

// HITLDecisionRequester extends controller.HITLRequester to return the full user decision including transient secrets.
type HITLDecisionRequester interface {
	controller.HITLRequester
	RequestHITLDecision(ctx context.Context, req controller.HITLRequest) (gateway.HITLResponse, error)
}

// Host coordinates session lifecycle, SQLite persistence, and forwards turns to the Controller.
type Host struct {
	store       session.Store
	controller  *controller.Controller
	pendingHITL sync.Map
}

// HostConfig holds parameters for constructing the Host.
type HostConfig struct {
	Store      session.Store
	Controller *controller.Controller
}

// NewHost creates a new Host backed by a SQLite session store and an Orchestrator Controller.
func NewHost(cfg HostConfig) (*Host, error) {
	if cfg.Store == nil {
		return nil, ErrNilStore
	}

	h := &Host{
		store:      cfg.Store,
		controller: cfg.Controller,
	}

	if h.controller != nil {
		h.controller.SetHITLRequester(h)
	}

	return h, nil
}

// ReloadRouter refreshes fast-path agent routing aliases on the underlying controller.
func (h *Host) ReloadRouter() error {
	if h.controller == nil {
		return nil
	}
	return h.controller.ReloadRouter()
}

// ExecuteTurn handles the inbound turn lifecycle: session resolution, SQLite recording, and controller delegation.
func (h *Host) ExecuteTurn(
	ctx context.Context,
	req gateway.InboundTurnRequest,
	eventCh chan<- gateway.OutboundEvent,
) error {
	turnID := fmt.Sprintf("turn_%d_%s", time.Now().UnixMilli(), uuid.New().String()[:6])

	// 1. Resolve or create persistent session in SQLite
	sess, err := h.store.GetOrCreateSession(ctx, req.SessionID, req.UserID, req.Channel)
	if err != nil {
		return fmt.Errorf("session store failed: %w", err)
	}
	sess = h.prepareSessionForTurn(ctx, sess, turnID, req.Prompt)

	// 2. Persist user message to SQLite
	var attachmentsJSON string
	if len(req.Attachments) > 0 {
		if rawAtt, serErr := json.Marshal(req.Attachments); serErr == nil {
			attachmentsJSON = string(rawAtt)
		}
	}
	userMsg := session.ChatMessage{
		SessionID:       sess.SessionID,
		TurnID:          turnID,
		Role:            "user",
		AgentName:       "user",
		Content:         req.Prompt,
		AttachmentsJSON: attachmentsJSON,
		CreatedAt:       time.Now().UTC(),
	}
	if err := h.store.AppendMessage(ctx, userMsg); err != nil {
		return fmt.Errorf("failed to record user message: %w", err)
	}

	// 3. Load and hydrate conversation history with preserved session context
	if compacted, cmpErr := compactHistoryIfNeeded(ctx, h.store, sess); cmpErr == nil && compacted != nil {
		sess = compacted
	}
	rawHistory, err := h.store.GetSessionHistory(ctx, sess.SessionID, defaultHistoryWindow)
	if err != nil {
		return fmt.Errorf("failed to load session history: %w", err)
	}
	hydratedHistory := buildHydratedHistory(sess, rawHistory)

	targetAgent := req.TargetAgent
	if (targetAgent == "" || targetAgent == "auto") && sess.ActiveAgent != "" && sess.ActiveAgent != "auto" {
		targetAgent = sess.ActiveAgent
	}

	// 4. Emit session verification status event
	eventCh <- gateway.OutboundEvent{
		SessionID: sess.SessionID,
		TraceID:   req.TraceID,
		Type:      gateway.EventStatusUpdate,
		AgentName: "Host",
		StatusMsg: "Session verified. Handing turn to Layer 2 Orchestrator Controller...",
	}

	channel := req.Channel
	if channel == "" {
		channel = sess.Channel
	}

	// 5. Construct execution context and forward to Controller
	turnCtx := controller.TurnContext{
		SessionID:           sess.SessionID,
		TurnID:              turnID,
		TraceID:             req.TraceID,
		Channel:             channel,
		Prompt:              req.Prompt,
		Attachments:         req.Attachments,
		TargetAgent:         targetAgent,
		Trigger:             req.Trigger,
		AllowedCapabilities: req.AllowedCapabilities,
		History:             hydratedHistory,
	}

	assistantReply, err := h.controller.Orchestrate(ctx, turnCtx, eventCh)
	if err != nil {
		return err
	}

	if ctx.Err() != nil && strings.TrimSpace(assistantReply) != "" {
		assistantReply = strings.TrimSpace(assistantReply) + "\n\n[Turn interrupted before completion]"
	}

	persistCtx, persistCancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer persistCancel()

	// 6. Persist assistant response and update preserved working context
	if err := h.persistAssistantResponse(persistCtx, sess.SessionID, turnID, assistantReply); err != nil {
		return err
	}
	capturePostTurnState(persistCtx, h.store, sess, turnID, req.Prompt, assistantReply)
	return nil
}

func (h *Host) prepareSessionForTurn(ctx context.Context, sess *session.Session, turnID, prompt string) *session.Session {
	if sess == nil {
		return nil
	}
	patch := session.SessionPatch{LastTurnID: &turnID}
	if sess.Title == "" && prompt != "" {
		title := deriveSessionTitle(prompt)
		patch.Title = &title
	}
	if sess.Status == session.SessionStatusPaused {
		active := session.SessionStatusActive
		patch.Status = &active
	}
	if updated, err := h.store.UpdateSession(ctx, sess.SessionID, patch); err == nil && updated != nil {
		return updated
	}
	return sess
}

// RequestHITL creates a persistent checkpoint in SQLite and alerts the client.
func (h *Host) RequestHITL(ctx context.Context, req controller.HITLRequest) (bool, error) {
	resp, err := h.RequestHITLDecision(ctx, req)
	return resp.Approved, err
}

// RequestHITLDecision creates a persistent checkpoint in SQLite, prompts the client, and returns the decision.
func (h *Host) RequestHITLDecision(ctx context.Context, req controller.HITLRequest) (gateway.HITLResponse, error) {
	requestID := fmt.Sprintf("req_%s", uuid.New().String())

	turnStateJSON := fmt.Sprintf(`{"turn_id":%q,"tool_name":%q}`, req.TurnID, req.ToolName)
	if req.Plan != nil {
		fullState := controller.CheckpointTurnState{
			SessionID:        req.SessionID,
			TurnID:           req.TurnID,
			SubtaskID:        req.SubtaskID,
			ToolName:         req.ToolName,
			ArgsJSON:         req.ArgsJSON,
			Plan:             req.Plan,
			CompletedOutputs: req.CompletedOutputs,
			TurnContext:      req.TurnContext,
		}
		if serialized, err := json.Marshal(fullState); err == nil {
			turnStateJSON = string(serialized)
		}
	}

	cp := session.Checkpoint{
		RequestID:       requestID,
		SessionID:       req.SessionID,
		Status:          session.CheckpointPendingApproval,
		TriggerType:     gateway.TriggerInteractive,
		TargetAgent:     "Manager",
		PendingToolName: req.ToolName,
		PendingToolArgs: req.ArgsJSON,
		TurnStateJSON:   turnStateJSON,
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	if err := h.store.SaveCheckpoint(ctx, cp); err != nil {
		return gateway.HITLResponse{}, fmt.Errorf("failed to save checkpoint: %w", err)
	}

	respCh := make(chan gateway.HITLResponse, 1)
	h.pendingHITL.Store(requestID, respCh)
	defer h.pendingHITL.Delete(requestID)

	reason := req.Reason
	if reason == "" {
		reason = fmt.Sprintf("Execution of %q requires human confirmation.", req.ToolName)
	}

	req.EventChan <- gateway.OutboundEvent{
		SessionID: req.SessionID,
		Type:      gateway.EventHITLRequest,
		AgentName: "Manager",
		HITL: &gateway.HITLApprovalPrompt{
			RequestID:        requestID,
			ToolName:         req.ToolName,
			Reason:           reason,
			ArgumentsJSON:    req.ArgsJSON,
			AvailableChoices: []string{"Approve", "Deny"},
			RequiresSecret:   req.RequiresSecret,
			SecretPrompt:     req.SecretPrompt,
		},
	}

	select {
	case <-ctx.Done():
		_ = h.store.UpdateCheckpointStatus(context.Background(), requestID, session.CheckpointCancelled)
		return gateway.HITLResponse{}, ctx.Err()
	case resp := <-respCh:
		auditStatus := "HITL_APPROVED"
		if !resp.Approved {
			auditStatus = "HITL_REJECTED"
		}
		_ = h.store.RecordToolAudit(ctx, session.ToolAuditEntry{
			SessionID: req.SessionID,
			TurnID:    req.TurnID,
			ToolName:  req.ToolName,
			RiskLevel: string(safety.RiskHigh),
			Status:    auditStatus,
			CreatedAt: time.Now().UTC(),
		})
		return resp, nil
	}
}

// ResumeFromCheckpoint rehydrates execution from SQLite after a process reboot or resumes pending approval.
func (h *Host) ResumeFromCheckpoint(
	ctx context.Context,
	requestID string,
	approved bool,
	feedback string,
	eventCh chan<- gateway.OutboundEvent,
) error {
	// If the in-memory channel is active, delegate directly to SubmitHITLResponse
	if _, loaded := h.pendingHITL.Load(requestID); loaded {
		return h.SubmitHITLResponse(ctx, gateway.HITLResponse{
			RequestID:    requestID,
			Approved:     approved,
			UserFeedback: feedback,
			RespondedAt:  time.Now().UTC(),
		})
	}

	// Process reboot / offline checkpoint: query SQLite
	cp, err := h.store.GetCheckpoint(ctx, requestID)
	if err != nil {
		return fmt.Errorf("failed to retrieve checkpoint %q: %w", requestID, err)
	}

	auditStatus := "HITL_APPROVED"
	newStatus := session.CheckpointResumed
	if !approved {
		auditStatus = "HITL_REJECTED"
		newStatus = session.CheckpointCancelled
	}

	_ = h.store.UpdateCheckpointStatus(ctx, requestID, newStatus)
	_ = h.store.RecordToolAudit(ctx, session.ToolAuditEntry{
		SessionID: cp.SessionID,
		TurnID:    requestID,
		ToolName:  cp.PendingToolName,
		RiskLevel: string(safety.RiskHigh),
		Status:    auditStatus,
		CreatedAt: time.Now().UTC(),
	})

	if !approved {
		return nil
	}

	var state controller.CheckpointTurnState
	if err := json.Unmarshal([]byte(cp.TurnStateJSON), &state); err != nil {
		return fmt.Errorf("failed to parse turn state from checkpoint: %w", err)
	}

	if state.Plan == nil || state.TurnContext == nil || h.controller == nil {
		return errors.New("cannot rehydrate DAG: incomplete checkpoint turn state or nil controller")
	}

	if eventCh == nil {
		discardCh := make(chan gateway.OutboundEvent, 64)
		eventCh = discardCh
		go func() {
			for range discardCh {
			}
		}()
	}

	assistantReply, err := h.controller.ResumeDAG(ctx, state, eventCh)
	if err != nil {
		return err
	}

	return h.persistAssistantResponse(ctx, cp.SessionID, state.TurnID, assistantReply)
}

// SubmitHITLResponse resolves a pending approval and resumes execution.
func (h *Host) SubmitHITLResponse(ctx context.Context, resp gateway.HITLResponse) error {
	chRaw, loaded := h.pendingHITL.LoadAndDelete(resp.RequestID)
	if !loaded {
		return h.handleOfflineCheckpointUpdate(ctx, resp)
	}

	ch, ok := chRaw.(chan gateway.HITLResponse)
	if !ok {
		return errors.New("internal error: invalid HITL channel type in registry")
	}

	status := session.CheckpointResumed
	if !resp.Approved {
		status = session.CheckpointCancelled
	}
	_ = h.store.UpdateCheckpointStatus(ctx, resp.RequestID, status)

	select {
	case ch <- resp:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Host) handleOfflineCheckpointUpdate(ctx context.Context, resp gateway.HITLResponse) error {
	status := session.CheckpointResumed
	if !resp.Approved {
		status = session.CheckpointCancelled
	}
	err := h.store.UpdateCheckpointStatus(ctx, resp.RequestID, status)
	if errors.Is(err, session.ErrCheckpointNotFound) {
		return ErrPendingApprovalNotFound
	}
	return err
}

func (h *Host) persistAssistantResponse(ctx context.Context, sessionID, turnID, content string) error {
	if content == "" {
		return nil
	}
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return h.store.AppendMessage(persistCtx, session.ChatMessage{
		SessionID: sessionID,
		TurnID:    turnID,
		Role:      "assistant",
		AgentName: "Manager",
		Content:   content,
		CreatedAt: time.Now().UTC(),
	})
}
