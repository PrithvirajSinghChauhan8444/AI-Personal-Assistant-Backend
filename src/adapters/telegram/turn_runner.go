package telegram

import (
	"context"
	"fmt"
	"os"
	"os/exec"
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
	statusDetail     string
	thoughtBuffer    strings.Builder
	thoughtPreview   string
	answerBuffer     strings.Builder
	finalized        bool
	quotaErr         string
	onQuotaExceeded  func(ctx context.Context, errMsg string)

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

// SetOnQuotaExceeded registers a callback invoked when a turn fails with an HTTP 429 / quota exceeded error.
func (r *TurnRunner) SetOnQuotaExceeded(fn func(ctx context.Context, errMsg string)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onQuotaExceeded = fn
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
		r.maybeNotifyQuota(ctx, err.Error())
		return err
	}

	r.ConsumeEvents(ctx, eventCh)
	return nil
}

// ConsumeEvents streams outbound events from an already-initiated turn or checkpoint resume to Telegram.
func (r *TurnRunner) ConsumeEvents(ctx context.Context, eventCh <-chan gateway.OutboundEvent) {
	// Start typing heartbeat
	heartbeatDone := make(chan struct{})
	defer close(heartbeatDone)
	go r.runTypingHeartbeat(ctx, heartbeatDone)

	// Send initial status message
	initialStatus := FormatStatusDetailHTML(r.currentPhase, "", "", "", "", "", "")
	if msgID, err := r.client.SendMessage(ctx, r.chatID, initialStatus); err == nil {
		r.mu.Lock()
		r.statusMsgID = msgID
		r.lastEditTime = time.Now()
		r.lastRenderedText = initialStatus
		r.mu.Unlock()
	}

	for ev := range eventCh {
		r.handleEvent(ctx, ev)
	}

	r.mu.Lock()
	quotaErr := r.quotaErr
	notFinalized := !r.finalized
	statusMsgID := r.statusMsgID
	if notFinalized && ctx.Err() != nil {
		r.finalized = true
	}
	r.mu.Unlock()

	if notFinalized && ctx.Err() != nil {
		cancelCtx := WithMessageThreadID(context.Background(), MessageThreadIDFromContext(ctx))
		cancelMsg := "🛑 <b>Turn cancelled.</b>"
		if statusMsgID != 0 {
			_ = r.client.EditMessageText(cancelCtx, r.chatID, statusMsgID, cancelMsg)
		} else {
			_, _ = r.client.SendMessage(cancelCtx, r.chatID, cancelMsg)
		}
		return
	}

	if quotaErr != "" {
		r.maybeNotifyQuota(ctx, quotaErr)
	}
}

func (r *TurnRunner) maybeNotifyQuota(ctx context.Context, errMsg string) {
	r.mu.Lock()
	cb := r.onQuotaExceeded
	r.mu.Unlock()
	if cb != nil && r.gw != nil && r.gw.IsQuotaExceeded(errMsg) {
		cb(ctx, errMsg)
	}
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

	case gateway.EventPlanDiagnostic:
		if strings.TrimSpace(ev.StatusMsg) != "" {
			r.statusDetail = strings.TrimSpace(ev.StatusMsg)
		} else if strings.TrimSpace(ev.Error) != "" {
			r.statusDetail = strings.TrimSpace(ev.Error)
		}
		r.requestThrottledEditLocked(ctx)

	case gateway.EventStatusUpdate:
		if strings.TrimSpace(ev.StatusMsg) != "" {
			r.statusDetail = strings.TrimSpace(ev.StatusMsg)
		}
		r.requestThrottledEditLocked(ctx)

	case gateway.EventThoughtChunk:
		if ev.TextDelta != "" {
			r.thoughtBuffer.WriteString(ev.TextDelta)
			r.thoughtPreview = summarizeThoughtPreview(r.thoughtBuffer.String())
			r.requestThrottledEditLocked(ctx)
		}

	case gateway.EventThoughtComplete:
		r.thoughtBuffer.Reset()
		r.thoughtPreview = ""
		r.requestThrottledEditLocked(ctx)

	case gateway.EventSubtaskStart:
		if ev.Subtask != nil {
			r.activeWorker = ev.Subtask.Worker
			r.activeSubtask = fmt.Sprintf("%s: %s", ev.Subtask.SubtaskID, ev.Subtask.Description)
		}
		r.requestThrottledEditLocked(ctx)

	case gateway.EventSubtaskProgress:
		if strings.TrimSpace(ev.StatusMsg) != "" {
			r.statusDetail = strings.TrimSpace(ev.StatusMsg)
		} else if ev.Subtask != nil && strings.TrimSpace(ev.Subtask.Description) != "" {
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
		r.thoughtBuffer.Reset()
		r.thoughtPreview = ""
		if strings.EqualFold(ev.AgentName, "summarizer") && r.activeWorker != "summarizer" {
			r.answerBuffer.Reset()
			r.activeWorker = "summarizer"
		}
		aDelta := ev.TextDelta
		r.answerBuffer.WriteString(aDelta)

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
		r.thoughtBuffer.Reset()
		r.thoughtPreview = ""
		r.finalizeTurnLocked(ctx, ev.Metrics)

	case gateway.EventTurnError:
		if r.finalized {
			return
		}
		r.finalized = true
		r.thoughtBuffer.Reset()
		r.thoughtPreview = ""
		errMsg := ev.Error
		if errMsg == "" {
			errMsg = ev.TextDelta
		}
		if r.gw != nil && r.gw.IsQuotaExceeded(errMsg) {
			r.quotaErr = errMsg
		}
		r.sendErrorMessageLocked(ctx, errMsg)
	}
}

func summarizeThoughtPreview(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	latest := ""
	for i := len(lines) - 1; i >= 0; i-- {
		cand := strings.TrimSpace(lines[i])
		if cand != "" {
			latest = cand
			break
		}
	}
	if latest == "" {
		return ""
	}
	const maxRunes = 140
	runes := []rune(latest)
	if len(runes) > maxRunes {
		return "..." + string(runes[len(runes)-maxRunes+3:])
	}
	return latest
}

func (r *TurnRunner) requestThrottledEditLocked(ctx context.Context) {
	if r.statusMsgID == 0 {
		return
	}

	newText := FormatStatusDetailHTML(r.currentPhase, r.planSummary, r.activeWorker, r.activeSubtask, r.activeTool, r.statusDetail, r.thoughtPreview)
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
		deferredCtx := WithMessageThreadID(context.Background(), MessageThreadIDFromContext(ctx))
		time.AfterFunc(r.throttleInterval-elapsed, func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.pendingEdit && r.statusMsgID != 0 {
				deferredText := FormatStatusDetailHTML(r.currentPhase, r.planSummary, r.activeWorker, r.activeSubtask, r.activeTool, r.statusDetail, r.thoughtPreview)
				if deferredText != r.lastRenderedText {
					_ = r.client.EditMessageText(deferredCtx, r.chatID, r.statusMsgID, deferredText)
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

	if r.sessionMgr != nil && r.sessionMgr.IsVoiceEnabled(r.chatID, MessageThreadIDFromContext(ctx)) && r.gw != nil {
		r.deliverVoiceReplyLocked(ctx, finalAnswer)
	}
}

func (r *TurnRunner) deliverVoiceReplyLocked(ctx context.Context, rawText string) {
	tmpDir, err := os.MkdirTemp("", "tg_voice_*")
	if err != nil {
		return
	}
	defer os.RemoveAll(tmpDir)

	wavPath := filepath.Join(tmpDir, "reply.wav")
	noPlay := false
	meta, err := r.gw.SpeakText(ctx, rawText, gateway.SpeechPlayOptions{
		OutputPath: wavPath,
		Play:       &noPlay,
		Summarize:  true,
		UserPrompt: r.prompt,
		Channel:    "telegram",
	})
	if err != nil {
		_, _ = r.client.SendMessage(ctx, r.chatID, fmt.Sprintf("⚠️ <i>Voice synthesis skipped: %s</i>", escapeTelegramHTML(err.Error())))
		return
	}

	caption := ""
	if meta.Engine != "" && meta.Voice != "" {
		caption = fmt.Sprintf("🔊 %s (%s)", meta.Engine, meta.Voice)
	}

	_ = r.client.SendChatAction(ctx, r.chatID, "record_voice")

	// Prefer native Telegram voice bubble (OGG/Opus) when ffmpeg + VoiceSender are available.
	if voiceSender, ok := r.client.(VoiceSender); ok {
		oggPath := filepath.Join(tmpDir, "reply.ogg")
		if convertWavToOpus(ctx, wavPath, oggPath) {
			if _, sendErr := voiceSender.SendVoiceWithConfirmation(ctx, r.chatID, oggPath, caption); sendErr == nil {
				return
			}
		}
	}
	if audioSender, ok := r.client.(AudioSender); ok {
		if _, sendErr := audioSender.SendAudioWithConfirmation(ctx, r.chatID, wavPath, caption); sendErr == nil {
			return
		}
	}
	_, _ = r.client.SendDocumentWithConfirmation(ctx, r.chatID, wavPath, caption)
}

func convertWavToOpus(ctx context.Context, wavPath, oggPath string) bool {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return false
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, ffmpegPath, "-y", "-i", wavPath, "-c:a", "libopus", "-b:a", "32k", oggPath)
	return cmd.Run() == nil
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
