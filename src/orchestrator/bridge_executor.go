package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"assistant/src/bridge/protocol"
	"assistant/src/bridge/supervisor"
	"assistant/src/gateway"
	"assistant/src/orchestrator/controller"
	"assistant/src/orchestrator/session"
)

type turnBridge interface {
	IsRunning() bool
	StartTurnWithOptions(ctx context.Context, sessionID, turnID string, payload *protocol.StartTurnPayload, opts supervisor.TurnOptions) (*supervisor.TurnHandle, error)
}

// BridgeTurnExecutor implements TurnExecutor by delegating execution across the Layer 4 Bridge to Python.
type BridgeTurnExecutor struct {
	bridge turnBridge
}

// NewBridgeTurnExecutor wraps a running Supervisor as an orchestrator TurnExecutor.
func NewBridgeTurnExecutor(s *supervisor.Supervisor) *BridgeTurnExecutor {
	return newBridgeTurnExecutorWithBridge(s)
}

func newBridgeTurnExecutorWithBridge(b turnBridge) *BridgeTurnExecutor {
	return &BridgeTurnExecutor{bridge: b}
}

// Execute transmits the turn to the Python cognitive plane and streams outbound gateway events.
func (b *BridgeTurnExecutor) Execute(ctx context.Context, input TurnExecutionInput, eventCh chan<- gateway.OutboundEvent) error {
	if b.bridge == nil {
		return fmt.Errorf("layer 4 bridge supervisor is not configured")
	}

	var hitlWg sync.WaitGroup
	opts := supervisor.TurnOptions{
		ConfirmationHandler: buildToolConfirmationHandler(input, eventCh, &hitlWg),
	}

	payload := b.buildStartTurnPayload(input)
	handle, err := b.bridge.StartTurnWithOptions(ctx, input.SessionID, input.TurnID, payload, opts)
	if err != nil {
		emitTurnError(eventCh, input, err.Error())
		return fmt.Errorf("failed to start bridge turn: %w", err)
	}

	var hadTokens atomic.Bool
	var streamWg sync.WaitGroup
	forwardBridgeStreams(handle, input, eventCh, &streamWg, &hadTokens)

	complete, execErr := awaitTurnCompletion(ctx, handle)
	streamWg.Wait()
	hitlWg.Wait()

	if execErr != nil {
		emitTurnError(eventCh, input, execErr.Error())
		return execErr
	}

	emitConfirmationFallbackToken(eventCh, input, complete, hadTokens.Load())

	eventCh <- gateway.OutboundEvent{
		SessionID: input.SessionID,
		TraceID:   input.TraceID,
		Type:      gateway.EventTurnComplete,
		AgentName: input.Decision.TargetAgent,
	}
	return nil
}

func forwardBridgeStreams(
	handle *supervisor.TurnHandle,
	input TurnExecutionInput,
	eventCh chan<- gateway.OutboundEvent,
	wg *sync.WaitGroup,
	hadTokens *atomic.Bool,
) {
	wg.Add(4)

	go func() {
		defer wg.Done()
		for token := range handle.Tokens() {
			if token != "" {
				hadTokens.Store(true)
			}
			eventCh <- gateway.OutboundEvent{
				SessionID: input.SessionID,
				TraceID:   input.TraceID,
				Type:      gateway.EventTokenChunk,
				AgentName: input.Decision.TargetAgent,
				TextDelta: token,
			}
		}
	}()

	go func() {
		defer wg.Done()
		for thought := range handle.Thoughts() {
			eventCh <- gateway.OutboundEvent{
				SessionID: input.SessionID,
				TraceID:   input.TraceID,
				Type:      gateway.EventThoughtChunk,
				AgentName: input.Decision.TargetAgent,
				TextDelta: thought,
			}
		}
	}()

	go func() {
		defer wg.Done()
		for tc := range handle.ToolCalls() {
			argsBytes, _ := json.Marshal(tc.Arguments)
			eventCh <- gateway.OutboundEvent{
				SessionID: input.SessionID,
				TraceID:   input.TraceID,
				Type:      gateway.EventToolCall,
				AgentName: input.Decision.TargetAgent,
				StatusMsg: fmt.Sprintf("Executing tool %s...", tc.ToolName),
				ToolCall: &gateway.ToolCallInfo{
					CallID:         tc.CallID,
					ToolName:       tc.ToolName,
					Arguments:      tc.Arguments,
					ArgsJSON:       string(argsBytes),
					IdempotencyKey: tc.IdempotencyKey,
				},
			}
		}
	}()

	go func() {
		defer wg.Done()
		for tr := range handle.ToolResults() {
			statusMsg := fmt.Sprintf("Tool %s completed (%dms)", tr.ToolName, tr.DurationMs)
			if tr.IsError {
				statusMsg = fmt.Sprintf("Tool %s failed (%dms)", tr.ToolName, tr.DurationMs)
			}
			eventCh <- gateway.OutboundEvent{
				SessionID: input.SessionID,
				TraceID:   input.TraceID,
				Type:      gateway.EventToolResult,
				AgentName: input.Decision.TargetAgent,
				StatusMsg: statusMsg,
				ToolResult: &gateway.ToolResultInfo{
					CallID:       tr.CallID,
					ToolName:     tr.ToolName,
					ExitCode:     tr.ExitCode,
					Output:       tr.Output,
					ArtifactPath: tr.ArtifactPath,
					DurationMs:   tr.DurationMs,
					IsError:      tr.IsError,
				},
			}
		}
	}()
}

func awaitTurnCompletion(ctx context.Context, handle *supervisor.TurnHandle) (*protocol.TurnCompletePayload, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case err := <-handle.Errors():
		return nil, err
	case complete := <-handle.Complete():
		if complete == nil {
			return nil, nil
		}
		if complete.Status == "cancelled" {
			return complete, context.Canceled
		}
		if complete.Status == "error" {
			return complete, fmt.Errorf("%s", complete.FinalResponse)
		}
		return complete, nil
	}
}

func emitTurnError(eventCh chan<- gateway.OutboundEvent, input TurnExecutionInput, errMsg string) {
	eventCh <- gateway.OutboundEvent{
		SessionID: input.SessionID,
		TraceID:   input.TraceID,
		Type:      gateway.EventTurnError,
		AgentName: input.Decision.TargetAgent,
		TextDelta: errMsg,
		Error:     errMsg,
	}
}

func emitConfirmationFallbackToken(
	eventCh chan<- gateway.OutboundEvent,
	input TurnExecutionInput,
	complete *protocol.TurnCompletePayload,
	hadTokens bool,
) {
	if hadTokens || complete == nil || complete.Status != "waiting_for_user_confirmation" {
		return
	}
	if strings.TrimSpace(complete.FinalResponse) == "" {
		return
	}
	eventCh <- gateway.OutboundEvent{
		SessionID: input.SessionID,
		TraceID:   input.TraceID,
		Type:      gateway.EventTokenChunk,
		AgentName: input.Decision.TargetAgent,
		TextDelta: complete.FinalResponse,
	}
}

func buildToolConfirmationHandler(
	input TurnExecutionInput,
	eventCh chan<- gateway.OutboundEvent,
	hitlWg *sync.WaitGroup,
) supervisor.ToolConfirmationHandler {
	return func(ctx context.Context, req supervisor.ToolConfirmationRequest) (supervisor.ToolConfirmationDecision, error) {
		if input.Trigger == gateway.TriggerAutonomous || input.HITLRequester == nil {
			return supervisor.ToolConfirmationDecision{}, nil
		}

		hitlWg.Add(1)
		defer hitlWg.Done()

		emitPhaseChange(ctx, eventCh, input, req.ToolName, gateway.PhaseWaitingApproval,
			fmt.Sprintf("Pausing execution. Tool %s requires human approval.", req.ToolName))

		hitlReq := controller.HITLRequest{
			SessionID:      input.SessionID,
			TurnID:         input.TurnID,
			ToolName:       req.ToolName,
			Reason:         formatConfirmationReason(req),
			ArgsJSON:       req.ArgsJSON,
			RequiresSecret: req.RequiresSecret,
			EventChan:      eventCh,
		}
		if req.RequiresSecret {
			hitlReq.SecretPrompt = "Enter sudo password"
		}

		decision, err := requestToolDecision(ctx, input.HITLRequester, hitlReq)
		if err != nil || !decision.Approved {
			return supervisor.ToolConfirmationDecision{}, err
		}

		emitPhaseChange(ctx, eventCh, input, req.ToolName, gateway.PhaseExecuting,
			fmt.Sprintf("Human approval granted. Resuming %s execution.", req.ToolName))
		return decision, nil
	}
}

func requestToolDecision(ctx context.Context, requester controller.HITLRequester, req controller.HITLRequest) (supervisor.ToolConfirmationDecision, error) {
	if decider, ok := requester.(HITLDecisionRequester); ok {
		resp, err := decider.RequestHITLDecision(ctx, req)
		return supervisor.ToolConfirmationDecision{
			Approved: resp.Approved,
			Secret:   resp.Secret,
		}, err
	}
	approved, err := requester.RequestHITL(ctx, req)
	return supervisor.ToolConfirmationDecision{Approved: approved}, err
}

func emitPhaseChange(
	ctx context.Context,
	eventCh chan<- gateway.OutboundEvent,
	input TurnExecutionInput,
	agentName string,
	phase gateway.ExecutionPhase,
	statusMsg string,
) {
	if agentName == "" {
		agentName = input.Decision.TargetAgent
	}
	select {
	case eventCh <- gateway.OutboundEvent{
		SessionID: input.SessionID,
		TurnID:    input.TurnID,
		TraceID:   input.TraceID,
		Type:      gateway.EventPhaseChange,
		Phase:     phase,
		AgentName: agentName,
		Timestamp: time.Now().UTC(),
		StatusMsg: statusMsg,
	}:
	case <-ctx.Done():
	}
}

func formatConfirmationReason(req supervisor.ToolConfirmationRequest) string {
	reason := strings.TrimSpace(req.Reason)
	cmd := strings.TrimSpace(req.Command)
	if reason != "" && cmd != "" {
		return fmt.Sprintf("%s (command: %s)", reason, cmd)
	}
	if reason != "" {
		return reason
	}
	if cmd != "" {
		return fmt.Sprintf("Command requires human confirmation: %s", cmd)
	}
	return fmt.Sprintf("Execution of %q requires human confirmation.", req.ToolName)
}

func toProtocolAttachments(items []gateway.MediaAttachment) []protocol.MediaAttachment {
	if len(items) == 0 {
		return nil
	}
	res := make([]protocol.MediaAttachment, 0, len(items))
	for _, item := range items {
		res = append(res, protocol.MediaAttachment{
			Path:     item.Path,
			MimeType: item.MimeType,
			Filename: item.Filename,
			URL:      item.URL,
		})
	}
	return res
}

func (b *BridgeTurnExecutor) buildStartTurnPayload(input TurnExecutionInput) *protocol.StartTurnPayload {
	chatMessages := make([]protocol.ChatMessage, 0, len(input.History))
	for _, m := range input.History {
		var msgAttachments []protocol.MediaAttachment
		if m.AttachmentsJSON != "" {
			var parsed []gateway.MediaAttachment
			if err := json.Unmarshal([]byte(m.AttachmentsJSON), &parsed); err == nil {
				msgAttachments = toProtocolAttachments(parsed)
			}
		}
		chatMessages = append(chatMessages, protocol.ChatMessage{
			Role:        string(m.Role),
			Content:     m.Content,
			Attachments: msgAttachments,
		})
	}

	target := input.Decision.TargetAgent
	if target == "" {
		target = "system"
	}

	turnCtx := map[string]any{
		"trace_id": input.TraceID,
		"trigger":  string(input.Trigger),
	}
	if input.Channel != "" {
		turnCtx["channel"] = string(input.Channel)
	}

	return &protocol.StartTurnPayload{
		TargetAgent: target,
		Prompt:      input.Prompt,
		Messages:    chatMessages,
		Attachments: toProtocolAttachments(input.Attachments),
		Context:     turnCtx,
	}
}

// ConvertToSessionMessages translates raw history to session.ChatMessage.
func ConvertToSessionMessages(msgs []protocol.ChatMessage) []session.ChatMessage {
	res := make([]session.ChatMessage, 0, len(msgs))
	for _, m := range msgs {
		res = append(res, session.ChatMessage{
			Role:    m.Role,
			Content: m.Content,
		})
	}
	return res
}
