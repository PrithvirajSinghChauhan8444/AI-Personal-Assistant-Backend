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
)

// BotService orchestrates the long-polling Telegram ingress daemon, security whitelisting,
// interactive commands, callback queries, and turn execution.
type BotService struct {
	client           BotClient
	gw               *gateway.Gateway
	sessionMgr       *SessionManager
	restarter        Restarter
	throttleInterval time.Duration
	pollingTimeout   time.Duration
	maxMessageLength int

	mu        sync.Mutex
	running   bool
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	busyMu    sync.Mutex
	busyChats map[int64]bool
}

// NewBotService constructs a new BotService instance with the given configuration.
func NewBotService(cfg Config) (*BotService, error) {
	if cfg.Client == nil {
		return nil, ErrClientNil
	}
	if cfg.Gateway == nil {
		return nil, fmt.Errorf("telegram: gateway cannot be nil")
	}

	throttle := cfg.ThrottleInterval
	if throttle <= 0 {
		throttle = DefaultThrottleInterval
	}

	timeout := cfg.PollingTimeout
	if timeout <= 0 {
		timeout = DefaultPollingTimeout
	}

	maxLen := cfg.MaxMessageLength
	if maxLen <= 0 {
		maxLen = DefaultMaxMessageLength
	}

	restarter := cfg.Restarter
	if restarter == nil {
		restarter = NewProcessRestarter(ProcessRestarterConfig{})
	}

	bot := &BotService{
		client:           cfg.Client,
		gw:               cfg.Gateway,
		sessionMgr:       NewSessionManager(cfg.AllowedUserIDs),
		restarter:        restarter,
		throttleInterval: throttle,
		pollingTimeout:   timeout,
		maxMessageLength: maxLen,
		busyChats:        make(map[int64]bool),
	}

	if pr, ok := restarter.(*ProcessRestarter); ok {
		pr.RegisterShutdown(bot.Stop)
	}

	return bot, nil
}

// Start initiates the long-polling ingress loop in a background goroutine.
func (s *BotService) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("telegram: bot service is already running")
	}
	pollCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.running = true
	s.mu.Unlock()

	// Register commands with Telegram UI for the native [/] menu button
	commands := []BotCommand{
		{Command: "start", Description: "Start interacting with AI assistant"},
		{Command: "help", Description: "Show available commands & instructions"},
		{Command: "getfile", Description: "Send a file from your system to Telegram"},
		{Command: "reset", Description: "Clear context and start fresh session"},
		{Command: "status", Description: "View live execution and active tasks"},
		{Command: "restart", Description: "Restart assistant server to apply changes"},
		{Command: "approve", Description: "Authorize a paused HITL action"},
		{Command: "deny", Description: "Reject a paused HITL action"},
	}
	_ = s.client.SetMyCommands(pollCtx, commands)

	// Check if this process was launched via a previous /restart command
	if s.restarter != nil {
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = s.restarter.CheckPendingRestart(pollCtx, s.client)
		}()
	}

	s.wg.Add(1)
	go s.pollLoop(pollCtx)
	return nil
}

// Stop gracefully terminates the polling loop and waits for active handlers to drain.
func (s *BotService) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	s.running = false
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()

	s.wg.Wait()
}

// SessionManager returns the underlying session manager.
func (s *BotService) SessionManager() *SessionManager {
	return s.sessionMgr
}

func (s *BotService) isChatBusy(chatID int64) bool {
	s.busyMu.Lock()
	defer s.busyMu.Unlock()
	return s.busyChats[chatID]
}

func (s *BotService) tryAcquireChat(chatID int64) bool {
	s.busyMu.Lock()
	defer s.busyMu.Unlock()
	if s.busyChats[chatID] {
		return false
	}
	s.busyChats[chatID] = true
	return true
}

func (s *BotService) releaseChat(chatID int64) {
	s.busyMu.Lock()
	defer s.busyMu.Unlock()
	delete(s.busyChats, chatID)
}

func (s *BotService) pollLoop(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "Recovered from panic in telegram poll loop: %v\n", r)
		}
		s.wg.Done()
	}()

	offset := 0
	timeoutSec := int(s.pollingTimeout.Seconds())
	if timeoutSec <= 0 {
		timeoutSec = 30
	}

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		updates, err := s.client.GetUpdates(ctx, offset, timeoutSec)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(1 * time.Second)
			continue
		}

		for _, update := range updates {
			if update.UpdateID >= offset {
				offset = update.UpdateID + 1
			}
			s.handleUpdate(ctx, update)
		}
	}
}

func (s *BotService) handleUpdate(ctx context.Context, update Update) {
	if update.Message != nil {
		s.handleMessage(ctx, update.Message)
	} else if update.CallbackQuery != nil {
		s.handleCallbackQuery(ctx, update.CallbackQuery)
	}
}

func (s *BotService) handleMessage(ctx context.Context, msg *Message) {
	if msg == nil || msg.Chat == nil || msg.From == nil {
		return
	}

	chatID := msg.Chat.ID
	userID := msg.From.ID
	isPrivate := msg.Chat.Type == "" || msg.Chat.Type == "private"
	text := strings.TrimSpace(msg.Text)

	// Check authorization
	if !s.sessionMgr.IsAuthorized(userID) {
		// Only send access denied in private chat or if user explicitly invoked a bot command
		if isPrivate || strings.HasPrefix(text, "/") {
			_, _ = s.client.SendMessage(ctx, chatID, FormatAccessDenied(userID))
		}
		return
	}

	if text == "" {
		return
	}

	if strings.HasPrefix(text, "/") {
		s.handleCommand(ctx, chatID, userID, text)
		return
	}

	// Handle simple approve/deny text replies to pending HITL requests
	if handled := s.checkPendingHITLTextReply(ctx, chatID, text); handled {
		return
	}

	// Guard against concurrent turns in the same chat
	if !s.tryAcquireChat(chatID) {
		_, _ = s.client.SendMessage(ctx, chatID, "⏳ A task is already in progress in this chat. Please wait for it to complete or use */reset*.")
		return
	}

	sessionID := s.sessionMgr.GetOrCreateSession(chatID)
	runner := NewTurnRunner(
		s.gw,
		s.client,
		chatID,
		userID,
		sessionID,
		text,
		s.throttleInterval,
		s.sessionMgr,
		s.maxMessageLength,
	)

	s.wg.Add(1)
	go func() {
		defer func() {
			s.releaseChat(chatID)
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "Recovered from panic in turn runner: %v\n", r)
			}
			s.wg.Done()
		}()
		_ = runner.Run(ctx)
	}()
}

func (s *BotService) handleCommand(ctx context.Context, chatID int64, userID int64, text string) {
	parts := strings.Fields(text)
	cmd := strings.ToLower(parts[0])
	if atIdx := strings.Index(cmd, "@"); atIdx != -1 {
		cmd = cmd[:atIdx] // Strip bot username suffix if present: /start@my_bot
	}

	switch cmd {
	case "/start":
		welcome := "👋 <b>Welcome to AI Personal Assistant</b>\n\n" + FormatHelp()
		_, _ = s.client.SendMessage(ctx, chatID, welcome)

	case "/help":
		_, _ = s.client.SendMessage(ctx, chatID, FormatHelp())

	case "/reset", "/clear", "/new":
		s.releaseChat(chatID)
		newSessID := s.sessionMgr.ResetSession(chatID)
		msg := fmt.Sprintf("🔄 <b>Session Reset</b>\nStarted fresh conversation session: <code>%s</code>", newSessID)
		_, _ = s.client.SendMessage(ctx, chatID, msg)

	case "/status":
		s.handleStatusCommand(ctx, chatID)

	case "/approve":
		feedback := strings.Join(parts[1:], " ")
		s.resolveHITL(ctx, chatID, true, feedback)

	case "/deny":
		feedback := strings.Join(parts[1:], " ")
		s.resolveHITL(ctx, chatID, false, feedback)

	case "/getfile", "/sendfile":
		s.handleGetFileCommand(ctx, chatID, parts[1:])

	case "/restart", "/reload":
		s.handleRestartCommand(ctx, chatID, userID, parts[1:])

	default:
		_, _ = s.client.SendMessage(ctx, chatID, "❓ Unknown command. Send <b>/help</b> for available options.")
	}
}

func (s *BotService) handleRestartCommand(ctx context.Context, chatID int64, userID int64, args []string) {
	if len(args) > 0 {
		lower := strings.ToLower(args[0])
		if lower == "help" || lower == "-h" || lower == "--help" {
			helpText := `🔄 <b>Restart Command Usage</b>
━━━━━━━━━━━━━━━━━━━━━━━━━━
• <b>/restart</b> — Rebuild latest code and restart server
• <b>/restart quick</b> (or <b>no-build</b>) — Restart server without recompiling Go (applies Python, prompt & config changes immediately)
• <b>/restart rebuild</b> — Force full binary recompile and restart
• <b>/reload</b> — Alias for /restart`
			_, _ = s.client.SendMessage(ctx, chatID, helpText)
			return
		}
	}

	if s.restarter == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> No process restarter configured on this server instance.")
		return
	}

	rebuild := true
	if len(args) > 0 {
		lower := strings.ToLower(args[0])
		if lower == "quick" || lower == "no-build" || lower == "skip-build" {
			rebuild = false
		} else if lower == "rebuild" || lower == "force" {
			rebuild = true
		}
	}

	// Release chat if a turn is busy
	if s.isChatBusy(chatID) {
		s.releaseChat(chatID)
		_, _ = s.client.SendMessage(ctx, chatID, "⏳ <b>Canceling active turn and preparing server restart...</b>")
	}

	stepText := "• Step 1/2: Validating configuration & compiling binary...\nPlease wait a moment."
	if !rebuild {
		stepText = "• Step 1/1: Validating configuration & reloading server...\nPlease wait a moment."
	}
	msg := fmt.Sprintf("🔄 <b>Initiating server restart...</b>\n%s", stepText)
	msgID, _ := s.client.SendMessage(ctx, chatID, msg)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "Recovered from panic in restart handler: %v\n", r)
			}
		}()

		req := RestartRequest{
			ChatID:    chatID,
			MessageID: msgID,
			UserID:    userID,
			Args:      args,
			Rebuild:   rebuild,
		}

		err := s.restarter.Restart(context.Background(), req, s.client)
		if err != nil {
			errMsg := fmt.Sprintf("❌ <b>Restart aborted!</b>\n\n<pre>%s</pre>\nThe server is still running safely.", escapeTelegramHTML(err.Error()))
			if msgID > 0 {
				_ = s.client.EditMessageText(context.Background(), chatID, msgID, errMsg)
			} else {
				_, _ = s.client.SendMessage(context.Background(), chatID, errMsg)
			}
		}
	}()
}

func (s *BotService) handleStatusCommand(ctx context.Context, chatID int64) {
	sessionID := s.sessionMgr.GetOrCreateSession(chatID)
	snap, err := s.gw.GetSnapshot(sessionID)
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("ℹ️ Session `%s` is currently idle.", sessionID))
		return
	}

	worker := snap.ActiveAgent
	tool := ""
	if snap.ActiveAction != nil {
		tool = snap.ActiveAction.Name
	}
	planText := ""
	if snap.Plan != nil {
		planText = fmt.Sprintf("%d subtasks planned", len(snap.Plan.SubTasks))
	}

	status := FormatStatusHTML(snap.Phase, planText, worker, "", tool)
	_, _ = s.client.SendMessage(ctx, chatID, status)
}

func (s *BotService) checkPendingHITLTextReply(ctx context.Context, chatID int64, text string) bool {
	lower := strings.ToLower(text)
	if lower == "approve" || lower == "yes" {
		return s.resolveHITL(ctx, chatID, true, "")
	}
	if lower == "deny" || lower == "no" {
		return s.resolveHITL(ctx, chatID, false, "")
	}
	return false
}

func (s *BotService) resolveHITL(ctx context.Context, chatID int64, approved bool, feedback string) bool {
	reqID, ok := s.sessionMgr.GetPendingHITL(chatID)
	if !ok || reqID == "" {
		return false
	}

	s.sessionMgr.ClearPendingHITL(chatID)
	err := s.gw.RespondHITL(ctx, gateway.HITLResponse{
		RequestID:    reqID,
		Approved:     approved,
		UserFeedback: feedback,
		RespondedAt:  time.Now().UTC(),
	})

	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ Failed to submit HITL decision: %v", err))
		return true
	}

	verdict := "Approved"
	if !approved {
		verdict = "Denied"
	}
	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("✔ Tool execution *%s* successfully.", verdict))
	return true
}

func (s *BotService) handleCallbackQuery(ctx context.Context, cb *CallbackQuery) {
	if cb == nil || cb.From == nil {
		return
	}

	userID := cb.From.ID
	if !s.sessionMgr.IsAuthorized(userID) {
		_ = s.client.AnswerCallbackQuery(ctx, cb.ID, "Unauthorized user")
		return
	}

	data := cb.Data
	if strings.HasPrefix(data, "hitl:approve:") {
		reqID := strings.TrimPrefix(data, "hitl:approve:")
		s.processCallbackHITL(ctx, cb, reqID, true)
	} else if strings.HasPrefix(data, "hitl:deny:") {
		reqID := strings.TrimPrefix(data, "hitl:deny:")
		s.processCallbackHITL(ctx, cb, reqID, false)
	}
}

func (s *BotService) processCallbackHITL(ctx context.Context, cb *CallbackQuery, reqID string, approved bool) {
	err := s.gw.RespondHITL(ctx, gateway.HITLResponse{
		RequestID:   reqID,
		Approved:    approved,
		RespondedAt: time.Now().UTC(),
	})

	if err != nil {
		_ = s.client.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf("Error: %v", err))
		return
	}

	verdict := "Approved"
	if !approved {
		verdict = "Denied"
	}

	_ = s.client.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf("Action %s", verdict))
	if cb.Message != nil && cb.Message.Chat != nil {
		s.sessionMgr.ClearPendingHITL(cb.Message.Chat.ID)
		updateText := fmt.Sprintf("✔ Decision recorded: *%s*", verdict)
		_ = s.client.EditMessageText(ctx, cb.Message.Chat.ID, cb.Message.MessageID, updateText)
	}
}

func (s *BotService) handleGetFileCommand(ctx context.Context, chatID int64, args []string) {
	if len(args) == 0 {
		usage := `📄 <b>File Dispatch Service</b>
━━━━━━━━━━━━━━━━━━━━━━━━━━
<b>Usage:</b> <code>/getfile &lt;file_path&gt;</code>
<b>Examples:</b>
• <code>/getfile ~/Documents/invoice.pdf</code>
• <code>/getfile ./workspace/output.txt</code>
• <code>/getfile /home/prit/report.docx</code>

Files are uploaded directly to this chat from your system.`
		_, _ = s.client.SendMessage(ctx, chatID, usage)
		return
	}

	rawPath := strings.TrimSpace(strings.Join(args, " "))
	rawPath = strings.Trim(rawPath, "\"'`")

	if strings.HasPrefix(rawPath, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			rawPath = filepath.Join(home, strings.TrimPrefix(rawPath, "~"))
		}
	}

	cleanPath := filepath.Clean(rawPath)
	stat, err := os.Stat(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("❌ <b>File Not Found</b>\n<code>%s</code> does not exist on your host system.", escapeTelegramHTML(cleanPath)))
			return
		}
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("❌ <b>Access Error</b>\nUnable to access file: %v", escapeTelegramHTML(err.Error())))
		return
	}

	if stat.IsDir() {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("📁 <b>Directory Specified</b>\n<code>%s</code> is a directory, not a file. Please specify a file path.", escapeTelegramHTML(cleanPath)))
		return
	}

	fileSize := stat.Size()
	const (
		cloudLimit = 50 * 1024 * 1024   // 50 MB
		localLimit = 2000 * 1024 * 1024 // 2 GB
	)

	isLocalServer := false
	if hc, ok := s.client.(*HTTPBotClient); ok {
		if !strings.Contains(hc.BaseURL(), "api.telegram.org") {
			isLocalServer = true
		}
	}

	if isLocalServer && fileSize > localLimit {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>File Exceeds 2GB Limit</b>\nFile size (%s) exceeds Telegram's 2000MB limit.", formatBytes(fileSize)))
		return
	} else if !isLocalServer && fileSize > cloudLimit {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>File Too Large (%s)</b>\nStandard Telegram cloud Bot API limits uploads to 50MB.\n\n💡 <b>Note:</b> Run a local Telegram Bot API server and set <code>TELEGRAM_API_URL</code> to transfer files up to 2GB.", formatBytes(fileSize)))
		return
	}

	_ = s.client.SendChatAction(ctx, chatID, "upload_document")

	caption := fmt.Sprintf("📄 %s (%s)", filepath.Base(cleanPath), formatBytes(fileSize))
	err = s.client.SendDocument(ctx, chatID, cleanPath, caption)
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("❌ <b>Upload Failed</b>\nFailed to deliver file to Telegram: %v", escapeTelegramHTML(err.Error())))
		return
	}
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
