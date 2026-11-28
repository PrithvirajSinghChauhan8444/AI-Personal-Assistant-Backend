package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"strings"
	"sync"
	"time"

	"assistant/src/gateway"
	"assistant/src/tools"
	"assistant/src/tools/fs"
	"assistant/src/tools/workspace"
)

// BotService orchestrates the long-polling Telegram ingress daemon, security whitelisting,
// interactive commands, callback queries, and turn execution.
type BotService struct {
	client           BotClient
	gw               *gateway.Gateway
	sessionMgr       *SessionManager
	restarter        Restarter
	configDir        string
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

	configDir := cfg.ConfigDir
	if configDir == "" {
		configDir = "config"
	}

	bot := &BotService{
		client:           cfg.Client,
		gw:               cfg.Gateway,
		sessionMgr:       NewSessionManagerWithStore(cfg.AllowedUserIDs, cfg.Store, cfg.SessionTimeout),
		restarter:        restarter,
		configDir:        configDir,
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
		{Command: "login", Description: "Connect Google Workspace account (get login link)"},
		{Command: "getfile", Description: "Send file(s), globs, or directories to Telegram"},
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

	// Handle OAuth authorization callback redirect URLs or codes pasted by user during login
	if s.checkPendingOAuthCallback(ctx, chatID, text) {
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

	case "/login", "/auth":
		s.handleLoginCommand(ctx, chatID, userID, parts[1:])

	case "/approve":
		feedback := strings.Join(parts[1:], " ")
		s.resolveHITL(ctx, chatID, true, feedback)

	case "/deny":
		feedback := strings.Join(parts[1:], " ")
		s.resolveHITL(ctx, chatID, false, feedback)

	case "/getfile", "/sendfile":
		s.handleGetFileCommand(ctx, chatID, parts[1:])

	case "/personas":
		s.handlePersonaCommand(ctx, chatID, nil)

	case "/persona":
		s.handlePersonaCommand(ctx, chatID, parts[1:])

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

func (s *BotService) handlePersonaCommand(ctx context.Context, chatID int64, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}

	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		target := strings.ToLower(strings.TrimSpace(args[0]))
		chosen, err := s.gw.SetActivePersona(target)
		if err != nil {
			_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Persona switch failed:</b> %s", html.EscapeString(err.Error())))
			return
		}
		msg := fmt.Sprintf("🎭 <b>Persona switched to</b> <code>%s</code>\n%s\n\n<i>Active immediately on your next message.</i>",
			html.EscapeString(chosen.ID), html.EscapeString(chosen.Description))
		_, _ = s.client.SendMessage(ctx, chatID, msg)
		return
	}

	personas, activeID, err := s.gw.ListPersonas()
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to list personas:</b> %s", html.EscapeString(err.Error())))
		return
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("🎭 <b>Assistant Personas</b> (Active: <code>%s</code>)\n\n", html.EscapeString(activeID)))
	for _, p := range personas {
		marker := "•"
		if p.Active {
			marker = "✅"
		}
		b.WriteString(fmt.Sprintf("%s <code>%s</code> — %s\n", marker, html.EscapeString(p.ID), html.EscapeString(p.Description)))
	}
	b.WriteString("\nSwitch anytime: <code>/persona &lt;name&gt;</code>")
	_, _ = s.client.SendMessage(ctx, chatID, b.String())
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
	filesOnly, targets := ParseGetFileArgs(args)
	if len(targets) == 0 {
		usage := `📄 <b>File Dispatch Service</b>
━━━━━━━━━━━━━━━━━━━━━━━━━━
<b>Usage:</b> <code>/getfile [--files] &lt;path...&gt;</code>

<b>Examples:</b>
• <b>Single file:</b> <code>/getfile ~/Documents/invoice.pdf</code>
• <b>Multiple files:</b> <code>/getfile ~/a.pdf "~/My Notes/b.txt"</code>
• <b>Glob pattern:</b> <code>/getfile ~/Downloads/*.pdf</code>
• <b>Directory (as .zip):</b> <code>/getfile ~/Documents/reports</code>
• <b>Directory (individual files):</b> <code>/getfile --files ~/Documents/reports</code>

Files and directories are uploaded directly to this chat with delivery confirmation.`
		_, _ = s.client.SendMessage(ctx, chatID, usage)
		return
	}

	dirMode := "archive"
	if filesOnly {
		dirMode = "files"
	}

	prep := fs.PrepareShareItems(targets, fs.ShareOptions{
		DirectoryMode: dirMode,
		Recursive:     true,
	})

	if len(prep.Items) == 0 {
		errSummary := FormatShareSummaryHTML(prep.Issues)
		if len(prep.Issues) == 1 && strings.Contains(strings.ToLower(prep.Issues[0].Error), "does not exist") {
			errSummary = fmt.Sprintf("❌ <b>File Not Found</b>\n<code>%s</code> does not exist on your host system.", escapeTelegramHTML(prep.Issues[0].Path))
		}
		_, _ = s.client.SendMessage(ctx, chatID, errSummary)
		return
	}

	// Ensure single non-archive file carries a clear filename+size caption
	if len(prep.Items) == 1 && !prep.Items[0].IsArchive && prep.Items[0].Caption == "" {
		prep.Items[0].Caption = fmt.Sprintf("📄 %s (%s)", prep.Items[0].FileName, formatBytes(prep.Items[0].SizeBytes))
	}

	statusText := fmt.Sprintf("📦 <b>Uploading %d item(s) to Telegram...</b>", len(prep.Items))
	if len(prep.Items) == 1 {
		statusText = fmt.Sprintf("📤 <b>Uploading</b> <code>%s</code> (%s)...", escapeTelegramHTML(prep.Items[0].FileName), formatBytes(prep.Items[0].SizeBytes))
	}
	statusMsgID, _ := s.client.SendMessage(ctx, chatID, statusText)

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer fs.CleanupShareItems(prep.Items)
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "Recovered from panic in getfile upload: %v\n", r)
			}
		}()

		handler := NewTelegramSessionShareHandler(s.client, chatID)
		deliveryResults, _ := handler.ShareFiles(ctx, prep.Items)
		allResults := make([]fs.ShareFileDeliveryResult, 0, len(deliveryResults)+len(prep.Issues))
		allResults = append(allResults, deliveryResults...)
		allResults = append(allResults, prep.Issues...)

		summaryHTML := FormatShareSummaryHTML(allResults)
		if statusMsgID > 0 {
			_ = s.client.EditMessageText(ctx, chatID, statusMsgID, summaryHTML)
		} else {
			_, _ = s.client.SendMessage(ctx, chatID, summaryHTML)
		}
	}()
}

func (s *BotService) handleLoginCommand(ctx context.Context, chatID int64, userID int64, args []string) {
	account := "auto"
	forceVerify := false
	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if lower == "force" || lower == "--force" || lower == "--force-verify" {
			forceVerify = true
			continue
		}
		if account == "auto" {
			account = trimmed
		}
	}

	if !s.tryAcquireChat(chatID) {
		_, _ = s.client.SendMessage(ctx, chatID, "⏳ A task is already in progress in this chat. Please wait for it to complete or use */reset*.")
		return
	}

	sessionID := s.sessionMgr.GetOrCreateSession(chatID)

	s.wg.Add(1)
	go func() {
		defer func() {
			s.releaseChat(chatID)
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "Recovered from panic in login command: %v\n", r)
			}
			s.wg.Done()
		}()

		authHandler := NewTelegramSessionAuthHandler(s.client, chatID)
		workspace.RegisterSessionAuthHandler(sessionID, authHandler)
		defer workspace.UnregisterSessionAuthHandler(sessionID)

		tool := workspace.NewGoogleAuthLoginTool(s.configDir)
		execCtx := tools.WithExecutionContext(ctx, tools.ExecutionContext{
			SessionID: sessionID,
			TurnID:    fmt.Sprintf("login_%d", time.Now().Unix()),
			CallID:    "call_login",
		})

		argsJSON, _ := json.Marshal(workspace.GoogleAuthLoginArgs{
			Account:     account,
			ForceVerify: forceVerify,
		})

		res, err := tool.Execute(execCtx, string(argsJSON))
		if err != nil || (res != nil && res.IsError) {
			errMsg := "authentication was cancelled or failed"
			if err != nil {
				errMsg = err.Error()
			} else if res != nil && res.Stderr != "" {
				errMsg = res.Stderr
			}
			_ = authHandler.OnAuthFailed(ctx, account, fmt.Errorf("%s", errMsg))
		} else if res != nil && strings.Contains(res.Stdout, "already verified") {
			forceCmd := "/login force"
			if account != "" && account != "auto" {
				forceCmd = fmt.Sprintf("/login %s force", account)
			}
			msg := fmt.Sprintf("✅ <b>Google Account Already Verified!</b>\n"+
				"Account <code>%s</code> is already authenticated and active.\n"+
				"<i>Use <code>%s</code> to force re-authentication.</i>",
				html.EscapeString(account), html.EscapeString(forceCmd))
			_, _ = s.client.SendMessage(ctx, chatID, msg)
		}
	}()
}

func (s *BotService) checkPendingOAuthCallback(ctx context.Context, chatID int64, text string) bool {
	sessionID := s.sessionMgr.GetOrCreateSession(chatID)
	pending, hasPending := workspace.GetPendingAuth(sessionID)
	if !hasPending {
		return false
	}

	trimmed := strings.TrimSpace(text)
	isCallback := strings.Contains(trimmed, "code=") ||
		strings.Contains(trimmed, "localhost:") ||
		(strings.HasPrefix(trimmed, "4/") && len(trimmed) > 20)

	if !isCallback {
		return false
	}

	_, _ = s.client.SendMessage(ctx, chatID, "🔄 <i>Processing authorization callback...</i>")

	err := workspace.ForwardOAuthCallback(pending.Port, trimmed)
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ Could not process authorization code: %v\nPlease try opening the link directly in your browser.", err))
		return true
	}

	return true
}
