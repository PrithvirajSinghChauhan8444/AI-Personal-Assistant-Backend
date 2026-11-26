package telegram

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"assistant/src/gateway"
	"assistant/src/tools/fs"
	"assistant/src/tools/workspace"
)

// TurnRunner executes a single turn lifecycle between Gateway and a Telegram chat.
type TurnRunner struct {
	gw               *gateway.Gateway
	client           BotClient
	chatID           int64
	userID           int64
	sessionID        string
	prompt           string
	throttleInterval time.Duration
	sessionMgr       *SessionManager
	maxMessageLength int

	mu               sync.Mutex
	statusMsgID      int
	lastEditTime     time.Time
	pendingEdit      bool
	lastRenderedText string
	currentPhase     gateway.ExecutionPhase
	activeWorker     string
	activeSubtask    string
	activeTool       string
	planSummary      string
	answerBuffer     strings.Builder
	finalized        bool

	uploadWg     sync.WaitGroup
	uploadMu     sync.Mutex
	uploadErrors []string
}

// NewTurnRunner constructs a TurnRunner for a single inbound Telegram request.
func NewTurnRunner(
	gw *gateway.Gateway,
	client BotClient,
	chatID int64,
	userID int64,
	sessionID string,
	prompt string,
	throttleInterval time.Duration,
	sessionMgr *SessionManager,
	maxLen int,
) *TurnRunner {
	if throttleInterval <= 0 {
		throttleInterval = DefaultThrottleInterval
	}
	if maxLen <= 0 {
		maxLen = DefaultMaxMessageLength
	}
	return &TurnRunner{
		gw:               gw,
		client:           client,
		chatID:           chatID,
		userID:           userID,
		sessionID:        sessionID,
		prompt:           prompt,
		throttleInterval: throttleInterval,
		sessionMgr:       sessionMgr,
		maxMessageLength: maxLen,
		currentPhase:     gateway.PhasePlanning,
	}
}

// Run submits the turn to the Gateway and processes the outbound event stream to completion.
func (r *TurnRunner) Run(ctx context.Context) error {
	// Register synchronous session file share handler so fs_share_file delivers directly
	// to this chat and receives real Telegram Bot API delivery confirmation.
	shareHandler := NewTelegramSessionShareHandler(r.client, r.chatID)
	fs.RegisterSessionShareHandler(r.sessionID, shareHandler)
	defer fs.UnregisterSessionShareHandler(r.sessionID)
	defer r.uploadWg.Wait()

	// Register session auth handler so google_auth_login delivers live authorization links
	// directly to this Telegram chat with interactive inline action buttons.
	authHandler := NewTelegramSessionAuthHandler(r.client, r.chatID)
	workspace.RegisterSessionAuthHandler(r.sessionID, authHandler)
	defer workspace.UnregisterSessionAuthHandler(r.sessionID)

	rawReq := gateway.InboundTurnRequest{
		SessionID: r.sessionID,
		UserID:    fmt.Sprintf("telegram:%d", r.userID),
		Channel:   gateway.ClientTypeTelegram,
		Trigger:   gateway.TriggerInteractive,
		Prompt:    r.prompt,
	}

	eventCh, _, err := r.gw.SubmitTurn(ctx, rawReq)
	if err != nil {
		r.sendErrorMessage(ctx, fmt.Sprintf("Failed to initiate turn: %v", err))
		return err
	}

	// Start typing heartbeat
	heartbeatDone := make(chan struct{})
	defer close(heartbeatDone)
	go r.runTypingHeartbeat(ctx, heartbeatDone)

	// Send initial status message
	initialStatus := FormatStatusHTML(r.currentPhase, "", "", "", "")
	if msgID, err := r.client.SendMessage(ctx, r.chatID, initialStatus); err == nil {
		r.mu.Lock()
		r.statusMsgID = msgID
		r.lastEditTime = time.Now()
		r.lastRenderedText = initialStatus
		r.mu.Unlock()
	}

	// Process event stream
	for ev := range eventCh {
		r.handleEvent(ctx, ev)
	}

	return nil
}

func (r *TurnRunner) runTypingHeartbeat(ctx context.Context, done <-chan struct{}) {
	_ = r.client.SendChatAction(ctx, r.chatID, string(ActionTyping))
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = r.client.SendChatAction(ctx, r.chatID, string(ActionTyping))
		}
	}
}

func (r *TurnRunner) handleEvent(ctx context.Context, ev gateway.OutboundEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()

	switch ev.Type {
	case gateway.EventPhaseChange:
		r.currentPhase = ev.Phase
		r.requestThrottledEditLocked(ctx)

	case gateway.EventPlanCreated:
		if ev.Plan != nil {
			r.planSummary = fmt.Sprintf("%d subtasks planned", len(ev.Plan.SubTasks))
		}
		r.requestThrottledEditLocked(ctx)

	case gateway.EventSubtaskStart:
		if ev.Subtask != nil {
			r.activeWorker = ev.Subtask.Worker
			r.activeSubtask = fmt.Sprintf("%s: %s", ev.Subtask.SubtaskID, ev.Subtask.Description)
		}
		r.requestThrottledEditLocked(ctx)

	case gateway.EventSubtaskComplete:
		r.activeSubtask = ""
		r.requestThrottledEditLocked(ctx)

	case gateway.EventSubtaskFailed:
		if ev.Subtask != nil {
			r.activeSubtask = fmt.Sprintf("%s (failed: %s)", ev.Subtask.SubtaskID, ev.Subtask.Error)
		}
		r.requestThrottledEditLocked(ctx)

	case gateway.EventToolCall:
		if ev.ToolCall != nil {
			r.activeTool = ev.ToolCall.ToolName
		}
		r.requestThrottledEditLocked(ctx)

	case gateway.EventToolResult:
		r.activeTool = ""
		if ev.ToolResult != nil && strings.EqualFold(ev.ToolResult.ToolName, "fs_share_file") && !ev.ToolResult.IsError {
			alreadyDispatched, items := ExtractShareFileTargets(ev.ToolResult)
			if !alreadyDispatched && len(items) > 0 {
				r.uploadWg.Add(1)
				go func(batch []fs.ShareFileItem) {
					defer r.uploadWg.Done()
					defer fs.CleanupShareItems(batch)
					handler := NewTelegramSessionShareHandler(r.client, r.chatID)
					results, _ := handler.ShareFiles(context.Background(), batch)
					for _, res := range results {
						if res.Status == "failed" {
							r.uploadMu.Lock()
							r.uploadErrors = append(r.uploadErrors, fmt.Sprintf("⚠️ Failed to upload file %s to Telegram: %s", res.FileName, res.Error))
							r.uploadMu.Unlock()
						}
					}
				}(items)
			}
		}
		r.requestThrottledEditLocked(ctx)

	case gateway.EventTokenChunk:
		if r.finalized {
			return
		}
		if strings.EqualFold(ev.AgentName, "summarizer") && r.activeWorker != "summarizer" {
			r.answerBuffer.Reset()
			r.activeWorker = "summarizer"
		}
		r.answerBuffer.WriteString(ev.TextDelta)

	case gateway.EventHITLRequest:
		r.handleHITLPromptLocked(ctx, ev.HITL)

	case gateway.EventTurnComplete:
		if r.finalized {
			return
		}
		// Guard against stray inner worker completions that lack orchestrator telemetry
		if ev.AgentName != "" && !strings.EqualFold(ev.AgentName, "orchestrator") && ev.Metrics == nil {
			return
		}
		r.finalized = true
		r.finalizeTurnLocked(ctx, ev.Metrics)

	case gateway.EventTurnError:
		if r.finalized {
			return
		}
		r.finalized = true
		r.sendErrorMessageLocked(ctx, ev.Error)
	}
}

func (r *TurnRunner) requestThrottledEditLocked(ctx context.Context) {
	if r.statusMsgID == 0 {
		return
	}

	newText := FormatStatusHTML(r.currentPhase, r.planSummary, r.activeWorker, r.activeSubtask, r.activeTool)
	if newText == r.lastRenderedText {
		return
	}

	now := time.Now()
	elapsed := now.Sub(r.lastEditTime)
	if elapsed >= r.throttleInterval {
		_ = r.client.EditMessageText(ctx, r.chatID, r.statusMsgID, newText)
		r.lastEditTime = now
		r.lastRenderedText = newText
		r.pendingEdit = false
	} else if !r.pendingEdit {
		r.pendingEdit = true
		time.AfterFunc(r.throttleInterval-elapsed, func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.pendingEdit && r.statusMsgID != 0 {
				deferredText := FormatStatusHTML(r.currentPhase, r.planSummary, r.activeWorker, r.activeSubtask, r.activeTool)
				if deferredText != r.lastRenderedText {
					_ = r.client.EditMessageText(context.Background(), r.chatID, r.statusMsgID, deferredText)
					r.lastRenderedText = deferredText
					r.lastEditTime = time.Now()
				}
				r.pendingEdit = false
			}
		})
	}
}

func (r *TurnRunner) handleHITLPromptLocked(ctx context.Context, hitl *gateway.HITLApprovalPrompt) {
	if hitl == nil {
		return
	}
	if r.sessionMgr != nil {
		r.sessionMgr.SetPendingHITL(r.chatID, hitl.RequestID)
	}

	text, markup := FormatHITLPrompt(hitl)
	_, _ = r.client.SendMessageWithMarkup(ctx, r.chatID, text, markup)
}

func (r *TurnRunner) finalizeTurnLocked(ctx context.Context, metrics *gateway.TurnMetrics) {
	// Ensure any fallback background document uploads complete before sending final answer.
	r.mu.Unlock()
	r.uploadWg.Wait()
	r.mu.Lock()

	if r.statusMsgID != 0 {
		_ = r.client.EditMessageText(ctx, r.chatID, r.statusMsgID, "✔ <b>Turn completed successfully.</b>")
	}

	finalAnswer := r.answerBuffer.String()
	r.uploadMu.Lock()
	if len(r.uploadErrors) > 0 {
		if strings.TrimSpace(finalAnswer) != "" {
			finalAnswer += "\n\n"
		}
		finalAnswer += strings.Join(r.uploadErrors, "\n")
	}
	r.uploadMu.Unlock()

	if strings.TrimSpace(finalAnswer) == "" {
		finalAnswer = "Turn completed successfully."
	}

	htmlFormatted := FormatToTelegramHTML(finalAnswer)
	chunks := ChunkTelegramHTML(htmlFormatted, r.maxMessageLength)

	// If response exceeds 5 messages or 18,000 characters, deliver as document attachment
	if len(chunks) > 5 || len(htmlFormatted) > 18000 {
		r.deliverAsDocumentLocked(ctx, finalAnswer, chunks, metrics)
	} else {
		for i, chunk := range chunks {
			if i == len(chunks)-1 && metrics != nil {
				footer := FormatMetricsHTML(metrics)
				if footer != "" {
					chunk += "\n\n" + footer
				}
			}
			_, _ = r.client.SendMessage(ctx, r.chatID, chunk)
		}
	}
}

func (r *TurnRunner) deliverAsDocumentLocked(ctx context.Context, rawContent string, fallbackChunks []string, metrics *gateway.TurnMetrics) {
	tmpDir, err := os.MkdirTemp("", "tg_doc_*")
	if err == nil {
		defer os.RemoveAll(tmpDir)
		docPath := filepath.Join(tmpDir, "assistant_response.md")
		if err := os.WriteFile(docPath, []byte(rawContent), 0644); err == nil {
			_ = r.client.SendChatAction(ctx, r.chatID, "upload_document")
			if _, err := r.client.SendDocumentWithConfirmation(ctx, r.chatID, docPath, "📄 Complete Assistant Response"); err == nil {
				summaryMsg := fmt.Sprintf("📄 <b>Complete Response Delivered as Document</b>\n\nThe response exceeds standard message limits (<i>%d characters</i>). Complete formatted output is attached above.", len(rawContent))
				if metrics != nil {
					footer := FormatMetricsHTML(metrics)
					if footer != "" {
						summaryMsg += "\n\n" + footer
					}
				}
				_, _ = r.client.SendMessage(ctx, r.chatID, summaryMsg)
				return
			}
		}
	}

	// Fallback to sequential message delivery if document generation/upload failed
	for i, chunk := range fallbackChunks {
		if i == len(fallbackChunks)-1 && metrics != nil {
			footer := FormatMetricsHTML(metrics)
			if footer != "" {
				chunk += "\n\n" + footer
			}
		}
		_, _ = r.client.SendMessage(ctx, r.chatID, chunk)
	}
}

func (r *TurnRunner) sendErrorMessage(ctx context.Context, errMsg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sendErrorMessageLocked(ctx, errMsg)
}

func (r *TurnRunner) sendErrorMessageLocked(ctx context.Context, errMsg string) {
	msg := fmt.Sprintf("✖ <b>Error:</b> %s", escapeTelegramHTML(errMsg))
	if r.statusMsgID != 0 {
		_ = r.client.EditMessageText(ctx, r.chatID, r.statusMsgID, msg)
	} else {
		_, _ = r.client.SendMessage(ctx, r.chatID, msg)
	}
}
