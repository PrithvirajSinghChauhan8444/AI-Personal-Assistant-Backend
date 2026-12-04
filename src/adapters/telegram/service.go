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
	"github.com/google/uuid"
)

type activeTurn struct {
	id     string
	cancel context.CancelFunc
}

// BotService orchestrates the long-polling Telegram ingress daemon, security whitelisting,
// interactive commands, callback queries, and turn execution.
type BotService struct {
	client           BotClient
	gw               *gateway.Gateway
	sessionMgr       *SessionManager
	restarter        Restarter
	daemonProvider   DaemonProvider
	configDir        string
	throttleInterval time.Duration
	pollingTimeout   time.Duration
	maxMessageLength int

	mu                  sync.Mutex
	running             bool
	pollCtx             context.Context
	cancel              context.CancelFunc
	wg                  sync.WaitGroup
	busyMu              sync.Mutex
	activeTurns         map[string]activeTurn
	consumerMu          sync.Mutex
	registeredConsumers map[string]struct{}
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
		client:              cfg.Client,
		gw:                  cfg.Gateway,
		sessionMgr:          NewSessionManagerWithStore(cfg.AllowedUserIDs, cfg.Store, cfg.SessionTimeout),
		restarter:           restarter,
		daemonProvider:      cfg.DaemonProvider,
		configDir:           configDir,
		throttleInterval:    throttle,
		pollingTimeout:      timeout,
		maxMessageLength:    maxLen,
		activeTurns:         make(map[string]activeTurn),
		registeredConsumers: make(map[string]struct{}),
	}

	if pr, ok := restarter.(*ProcessRestarter); ok {
		pr.RegisterShutdown(bot.Stop)
	}

	return bot, nil
}

// SetDaemonProvider attaches a background daemon supervisor provider to the bot service.
func (s *BotService) SetDaemonProvider(dp DaemonProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.daemonProvider = dp
}

// Start initiates the long-polling ingress loop in a background goroutine.
func (s *BotService) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("telegram: bot service is already running")
	}
	pollCtx, cancel := context.WithCancel(ctx)
	s.pollCtx = pollCtx
	s.cancel = cancel
	s.running = true
	s.mu.Unlock()

	// Register wildcard autonomous consumer so background watcher alerts reach Telegram
	if s.gw != nil {
		s.ensureAutonomousConsumer("*")
	}

	// Register commands with Telegram UI for the native [/] menu button
	commands := []BotCommand{
		{Command: "start", Description: "Start interacting with AI assistant"},
		{Command: "help", Description: "Show available commands & instructions"},
		{Command: "cancel", Description: "Cancel the currently running turn"},
		{Command: "status", Description: "View live execution & system vitals"},
		{Command: "switch", Description: "Target a specific agent or auto mode"},
		{Command: "agents", Description: "List registered agents & models"},
		{Command: "agent", Description: "Manage agents (enable, disable, model)"},
		{Command: "models", Description: "List available Google GenAI models"},
		{Command: "model", Description: "Update assigned model for an agent"},
		{Command: "persona", Description: "View or switch active assistant persona"},
		{Command: "voice", Description: "Toggle voice-note replies (/voice on|off|kokoro|piper)"},
		{Command: "curiosity", Description: "Enter Curiosity PC & profile audit mode"},
		{Command: "session", Description: "Show active session ID, agent & model"},
		{Command: "sessions", Description: "List saved conversation sessions"},
		{Command: "resume", Description: "Resume latest or specific session"},
		{Command: "history", Description: "View recent messages in current session"},
		{Command: "rename", Description: "Rename the active session"},
		{Command: "fork", Description: "Branch a new session from current one"},
		{Command: "archive", Description: "Archive a conversation session"},
		{Command: "delete", Description: "Permanently delete a saved session"},
		{Command: "checkpoint", Description: "Save state & inspect pending approvals"},
		{Command: "daemons", Description: "View background daemon statuses"},
		{Command: "daemon", Description: "Control daemons (start, stop, restart)"},
		{Command: "login", Description: "Connect Google Workspace account (get login link)"},
		{Command: "getfile", Description: "Send file(s), globs, or directories to Telegram"},
		{Command: "reset", Description: "Clear context and start fresh session"},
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

	if s.gw != nil {
		s.consumerMu.Lock()
		for sessID := range s.registeredConsumers {
			s.gw.UnregisterAutonomousConsumer(sessID)
		}
		s.registeredConsumers = make(map[string]struct{})
		s.consumerMu.Unlock()
	}

	s.wg.Wait()
}

func (s *BotService) serviceContext() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pollCtx != nil {
		return s.pollCtx
	}
	return context.Background()
}

func (s *BotService) ensureAutonomousConsumer(sessionID string) {
	if s.gw == nil || sessionID == "" {
		return
	}
	s.consumerMu.Lock()
	defer s.consumerMu.Unlock()
	if _, exists := s.registeredConsumers[sessionID]; exists {
		return
	}
	s.registeredConsumers[sessionID] = struct{}{}
	s.gw.RegisterAutonomousConsumer(sessionID, s.handleAutonomousTurn)
}

// SessionManager returns the underlying session manager.
func (s *BotService) SessionManager() *SessionManager {
	return s.sessionMgr
}

func (s *BotService) isChatBusy(chatID int64) bool {
	return s.isTopicBusy(chatID, 0)
}

func (s *BotService) isTopicBusy(chatID int64, threadID int) bool {
	s.busyMu.Lock()
	defer s.busyMu.Unlock()
	_, busy := s.activeTurns[chatTopicKey(chatID, threadID)]
	return busy
}

func (s *BotService) tryAcquireTurn(chatID int64, threadID int, cancel context.CancelFunc) (string, bool) {
	key := chatTopicKey(chatID, threadID)
	s.busyMu.Lock()
	defer s.busyMu.Unlock()
	if _, busy := s.activeTurns[key]; busy {
		return "", false
	}
	turnID := uuid.NewString()[:8]
	s.activeTurns[key] = activeTurn{id: turnID, cancel: cancel}
	return turnID, true
}

func (s *BotService) releaseTurn(chatID int64, threadID int, turnID string) {
	key := chatTopicKey(chatID, threadID)
	s.busyMu.Lock()
	defer s.busyMu.Unlock()
	if cur, ok := s.activeTurns[key]; ok && (turnID == "" || cur.id == turnID) {
		delete(s.activeTurns, key)
	}
}

func (s *BotService) cancelActiveTurn(chatID int64, threadID int) bool {
	key := chatTopicKey(chatID, threadID)
	s.busyMu.Lock()
	cur, ok := s.activeTurns[key]
	if ok {
		delete(s.activeTurns, key)
	}
	s.busyMu.Unlock()
	if ok && cur.cancel != nil {
		cur.cancel()
		return true
	}
	return false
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
	threadID := msg.MessageThreadID
	msgCtx := WithMessageThreadID(ctx, threadID)
	isPrivate := msg.Chat.Type == "" || msg.Chat.Type == "private"
	text := strings.TrimSpace(msg.Text)

	// Check authorization
	if !s.sessionMgr.IsAuthorized(userID) {
		// Only send access denied in private chat or if user explicitly invoked a bot command
		if isPrivate || strings.HasPrefix(text, "/") {
			_, _ = s.client.SendMessage(msgCtx, chatID, FormatAccessDenied(userID))
		}
		return
	}

	if text == "" {
		return
	}

	// Handle OAuth authorization callback redirect URLs or codes pasted by user during login
	if s.checkPendingOAuthCallbackTopic(msgCtx, chatID, threadID, text) {
		return
	}

	if strings.HasPrefix(text, "/") {
		s.handleCommand(msgCtx, chatID, userID, threadID, text)
		return
	}

	// Handle simple approve/deny text replies to pending HITL requests
	if handled := s.checkPendingHITLTextReply(msgCtx, chatID, threadID, text); handled {
		return
	}

	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	s.ensureAutonomousConsumer(sessionID)

	prompt := enrichPromptWithReplyContext(text, msg.ReplyToMessage)
	s.startTurnAsync(msgCtx, chatID, userID, threadID, sessionID, prompt)
}

func enrichPromptWithReplyContext(text string, reply *Message) string {
	if reply == nil {
		return text
	}
	quoted := strings.TrimSpace(reply.Text)
	if quoted == "" {
		return text
	}
	sender := "previous message"
	if reply.From != nil {
		if reply.From.IsBot {
			sender = "assistant"
		} else if reply.From.FirstName != "" {
			sender = reply.From.FirstName
		} else if reply.From.Username != "" {
			sender = "@" + reply.From.Username
		}
	}
	return fmt.Sprintf("[Replying to %s: %q]\n\n%s", sender, truncateForTelegram(quoted, 400), text)
}

func (s *BotService) startTurnAsync(ctx context.Context, chatID int64, userID int64, threadID int, sessionID string, prompt string) {
	turnCtx, turnCancel := context.WithCancel(WithMessageThreadID(ctx, threadID))
	turnID, acquired := s.tryAcquireTurn(chatID, threadID, turnCancel)
	if !acquired {
		turnCancel()
		_, _ = s.client.SendMessage(ctx, chatID, "⏳ A task is already in progress in this chat. Wait for it to finish, send <b>/cancel</b>, or use <b>/reset</b>.")
		return
	}

	runner := NewTurnRunner(
		s.gw,
		s.client,
		chatID,
		userID,
		sessionID,
		prompt,
		s.throttleInterval,
		s.sessionMgr,
		s.maxMessageLength,
	)
	runner.SetOnQuotaExceeded(func(cbCtx context.Context, errMsg string) {
		s.sendQuotaFallbackPrompt(WithMessageThreadID(s.serviceContext(), threadID), chatID, threadID, sessionID, prompt, errMsg)
	})

	s.wg.Add(1)
	go func() {
		defer func() {
			turnCancel()
			s.releaseTurn(chatID, threadID, turnID)
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "Recovered from panic in turn runner: %v\n", r)
			}
			s.wg.Done()
		}()
		_ = runner.Run(turnCtx)
	}()
}

func (s *BotService) handleCommand(ctx context.Context, chatID int64, userID int64, threadID int, text string) {
	parts := strings.Fields(text)
	cmd := strings.ToLower(parts[0])
	if atIdx := strings.Index(cmd, "@"); atIdx != -1 {
		cmd = cmd[:atIdx] // Strip bot username suffix if present: /start@my_bot
	}
	args := parts[1:]

	switch cmd {
	case "/start":
		welcome := "👋 <b>Welcome to AI Personal Assistant</b>\n\n" + FormatHelp()
		_, _ = s.client.SendMessage(ctx, chatID, welcome)

	case "/help":
		_, _ = s.client.SendMessage(ctx, chatID, FormatHelp())

	case "/cancel", "/stop":
		s.handleCancelCommand(ctx, chatID, threadID)

	case "/reset", "/clear", "/new":
		s.cancelActiveTurn(chatID, threadID)
		newSessID := s.sessionMgr.ResetTopicSession(chatID, threadID)
		s.ensureAutonomousConsumer(newSessID)
		msg := fmt.Sprintf("🔄 <b>Session Reset</b>\nStarted fresh conversation session: <code>%s</code>", newSessID)
		_, _ = s.client.SendMessage(ctx, chatID, msg)

	case "/status":
		s.handleStatusCommand(ctx, chatID, threadID)

	case "/switch":
		s.handleSwitchCommand(ctx, chatID, threadID, args)

	case "/agents":
		s.handleAgentsListCommand(ctx, chatID, threadID)

	case "/agent":
		s.handleAgentCommand(ctx, chatID, threadID, args)

	case "/models":
		s.handleModelsListCommand(ctx, chatID)

	case "/model":
		s.handleModelCommand(ctx, chatID, args)

	case "/curiosity", "/audit":
		s.handleCuriosityCommand(ctx, chatID, userID, threadID, args)

	case "/session":
		s.handleSessionCommand(ctx, chatID, threadID)

	case "/sessions":
		s.handleSessionsListCommand(ctx, chatID, userID, threadID)

	case "/resume":
		s.handleResumeCommand(ctx, chatID, userID, threadID, args)

	case "/history":
		s.handleHistoryCommand(ctx, chatID, threadID, args)

	case "/rename":
		s.handleRenameCommand(ctx, chatID, threadID, args)

	case "/fork":
		s.handleForkCommand(ctx, chatID, userID, threadID, args)

	case "/archive":
		s.handleArchiveCommand(ctx, chatID, threadID, args)

	case "/delete":
		s.handleDeleteCommand(ctx, chatID, threadID, args)

	case "/checkpoint", "/checkpoints":
		s.handleCheckpointCommand(ctx, chatID, threadID)

	case "/daemons":
		s.handleDaemonsListCommand(ctx, chatID)

	case "/daemon":
		s.handleDaemonCommand(ctx, chatID, args)

	case "/login", "/auth":
		s.handleLoginCommand(ctx, chatID, userID, threadID, args)

	case "/approve":
		feedback := strings.Join(args, " ")
		if !s.resolveHITL(ctx, chatID, threadID, true, feedback) {
			_, _ = s.client.SendMessage(ctx, chatID, "ℹ️ No pending HITL approval found for this session.")
		}

	case "/deny":
		feedback := strings.Join(args, " ")
		if !s.resolveHITL(ctx, chatID, threadID, false, feedback) {
			_, _ = s.client.SendMessage(ctx, chatID, "ℹ️ No pending HITL approval found for this session.")
		}

	case "/getfile", "/sendfile":
		s.handleGetFileCommand(ctx, chatID, args)

	case "/personas":
		s.handlePersonaCommand(ctx, chatID, nil)

	case "/persona":
		s.handlePersonaCommand(ctx, chatID, args)

	case "/voice":
		s.handleVoiceCommand(ctx, chatID, threadID, args)

	case "/restart", "/reload":
		s.handleRestartCommand(ctx, chatID, userID, threadID, args)

	default:
		_, _ = s.client.SendMessage(ctx, chatID, "❓ Unknown command. Send <b>/help</b> for available options.")
	}
}

func (s *BotService) handleRestartCommand(ctx context.Context, chatID int64, userID int64, threadID int, args []string) {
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
	if s.isTopicBusy(chatID, threadID) {
		s.cancelActiveTurn(chatID, threadID)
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

func (s *BotService) handleVoiceCommand(ctx context.Context, chatID int64, threadID int, args []string) {
	rawArg := strings.Join(args, " ")
	action, engine, err := gateway.ParseVoiceCommand(rawArg)
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ %s", html.EscapeString(err.Error())))
		return
	}

	switch action {
	case "on":
		s.sessionMgr.SetVoiceEnabled(chatID, threadID, true)
	case "off":
		s.sessionMgr.SetVoiceEnabled(chatID, threadID, false)
	case "toggle":
		s.sessionMgr.SetVoiceEnabled(chatID, threadID, !s.sessionMgr.IsVoiceEnabled(chatID, threadID))
	case "engine":
		if s.gw == nil {
			_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
			return
		}
		if _, updErr := s.gw.UpdateSpeechConfig(gateway.SpeechConfigUpdate{Engine: &engine}); updErr != nil {
			_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to update speech engine:</b> %s", html.EscapeString(updErr.Error())))
			return
		}
		s.sessionMgr.SetVoiceEnabled(chatID, threadID, true)
	}

	enabled := s.sessionMgr.IsVoiceEnabled(chatID, threadID)
	statusText := "OFF"
	if enabled {
		statusText = "ON (voice-note replies enabled)"
	}
	cfgLine := ""
	if s.gw != nil {
		if cfg, cfgErr := s.gw.GetSpeechConfig(); cfgErr == nil {
			voice := cfg.VoiceKokoro
			if cfg.Engine == "piper" {
				voice = cfg.VoicePiper
			}
			cfgLine = fmt.Sprintf("\n<i>Engine:</i> <code>%s</code> · <i>Voice:</i> <code>%s</code> · <i>Speed:</i> <code>%.1fx</code>",
				html.EscapeString(cfg.Engine), html.EscapeString(voice), cfg.Speed)
		}
	}
	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("🔊 <b>Voice Replies:</b> <code>%s</code>%s", statusText, cfgLine))
}

func (s *BotService) checkPendingHITLTextReply(ctx context.Context, chatID int64, threadID int, text string) bool {
	lower := strings.ToLower(text)
	if lower == "approve" || lower == "yes" {
		return s.resolveHITL(ctx, chatID, threadID, true, "")
	}
	if lower == "deny" || lower == "no" {
		return s.resolveHITL(ctx, chatID, threadID, false, "")
	}
	return false
}

func (s *BotService) resolveHITL(ctx context.Context, chatID int64, threadID int, approved bool, feedback string) bool {
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	reqID, ok := s.sessionMgr.GetPendingHITL(chatID)
	isOfflineCheckpoint := false

	if s.gw != nil && sessionID != "" {
		if cps, cpErr := s.gw.GetPendingCheckpoints(ctx, sessionID); cpErr == nil && len(cps) > 0 {
			var matched *gateway.PendingCheckpointInfo
			if ok && reqID != "" {
				for i := range cps {
					if cps[i].RequestID == reqID {
						matched = &cps[i]
						break
					}
				}
			}
			if matched == nil {
				matched = &cps[0]
				reqID = matched.RequestID
				ok = true
			}
			if !matched.IsLiveInMemory {
				isOfflineCheckpoint = true
			}
		}
	}

	if !ok || reqID == "" {
		return false
	}

	s.sessionMgr.ClearPendingHITL(chatID)

	if isOfflineCheckpoint {
		return s.resumeOfflineCheckpointAsync(ctx, chatID, threadID, sessionID, reqID, approved, feedback)
	}

	err := s.gw.RespondHITL(ctx, gateway.HITLResponse{
		RequestID:    reqID,
		SessionID:    sessionID,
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

func (s *BotService) resumeOfflineCheckpointAsync(ctx context.Context, chatID int64, threadID int, sessionID, reqID string, approved bool, feedback string) bool {
	if !approved {
		eventCh, err := s.gw.ResumeCheckpoint(ctx, reqID, false, feedback)
		if err != nil {
			_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ Failed to reject checkpoint: %v", err))
			return true
		}
		for range eventCh {
		}
		_, _ = s.client.SendMessage(ctx, chatID, "✔ Persisted HITL checkpoint *Denied* and cancelled.")
		return true
	}

	resumeCtx, cancel := context.WithCancel(WithMessageThreadID(s.serviceContext(), threadID))
	turnID, acquired := s.tryAcquireTurn(chatID, threadID, cancel)
	if !acquired {
		cancel()
		_, _ = s.client.SendMessage(ctx, chatID, "⏳ Another turn is already active in this chat.")
		return true
	}

	eventCh, err := s.gw.ResumeCheckpoint(resumeCtx, reqID, true, feedback)
	if err != nil {
		cancel()
		s.releaseTurn(chatID, threadID, turnID)
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ Failed to resume checkpoint: %v", err))
		return true
	}

	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("▶ <b>Resuming persisted checkpoint</b> <code>%s</code>...", html.EscapeString(reqID)))

	runner := NewTurnRunner(
		s.gw,
		s.client,
		chatID,
		0,
		sessionID,
		"",
		s.throttleInterval,
		s.sessionMgr,
		s.maxMessageLength,
	)

	s.wg.Add(1)
	go func() {
		defer func() {
			cancel()
			s.releaseTurn(chatID, threadID, turnID)
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "Recovered from panic in checkpoint resume: %v\n", r)
			}
			s.wg.Done()
		}()
		runner.ConsumeEvents(resumeCtx, eventCh)
	}()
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

	cbCtx := ctx
	if cb.Message != nil && cb.Message.MessageThreadID > 0 {
		cbCtx = WithMessageThreadID(ctx, cb.Message.MessageThreadID)
	}

	data := cb.Data
	if strings.HasPrefix(data, "hitl:approve:") {
		reqID := strings.TrimPrefix(data, "hitl:approve:")
		s.processCallbackHITL(cbCtx, cb, reqID, true)
	} else if strings.HasPrefix(data, "hitl:deny:") {
		reqID := strings.TrimPrefix(data, "hitl:deny:")
		s.processCallbackHITL(cbCtx, cb, reqID, false)
	} else if strings.HasPrefix(data, "quota:") {
		s.handleQuotaCallback(cbCtx, cb, data)
	}
}

func (s *BotService) processCallbackHITL(ctx context.Context, cb *CallbackQuery, reqID string, approved bool) {
	var chatID int64
	var threadID int
	if cb.Message != nil && cb.Message.Chat != nil {
		chatID = cb.Message.Chat.ID
		threadID = cb.Message.MessageThreadID
	}

	sessionID := ""
	if chatID != 0 {
		sessionID = s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	}

	// Check if this checkpoint is an offline persisted checkpoint (e.g. after server restart)
	isOffline := false
	if s.gw != nil && sessionID != "" {
		if cps, cpErr := s.gw.GetPendingCheckpoints(ctx, sessionID); cpErr == nil {
			for _, cp := range cps {
				if cp.RequestID == reqID && !cp.IsLiveInMemory {
					isOffline = true
					break
				}
			}
		}
	}

	if isOffline && chatID != 0 {
		verdict := "Approved"
		if !approved {
			verdict = "Denied"
		}
		_ = s.client.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf("Action %s", verdict))
		s.sessionMgr.ClearPendingHITL(chatID)
		if cb.Message != nil {
			_ = s.client.EditMessageText(ctx, chatID, cb.Message.MessageID, fmt.Sprintf("✔ Decision recorded: *%s*", verdict))
		}
		s.resumeOfflineCheckpointAsync(ctx, chatID, threadID, sessionID, reqID, approved, "")
		return
	}

	err := s.gw.RespondHITL(ctx, gateway.HITLResponse{
		RequestID:   reqID,
		SessionID:   sessionID,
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

func (s *BotService) handleLoginCommand(ctx context.Context, chatID int64, userID int64, threadID int, args []string) {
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

	loginCtx, loginCancel := context.WithCancel(WithMessageThreadID(ctx, threadID))
	turnID, acquired := s.tryAcquireTurn(chatID, threadID, loginCancel)
	if !acquired {
		loginCancel()
		_, _ = s.client.SendMessage(ctx, chatID, "⏳ A task is already in progress in this chat. Please wait for it to complete or use */reset*.")
		return
	}

	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)

	s.wg.Add(1)
	go func() {
		defer func() {
			loginCancel()
			s.releaseTurn(chatID, threadID, turnID)
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "Recovered from panic in login command: %v\n", r)
			}
			s.wg.Done()
		}()

		authHandler := NewTelegramSessionAuthHandler(s.client, chatID)
		workspace.RegisterSessionAuthHandler(sessionID, authHandler)
		defer workspace.UnregisterSessionAuthHandler(sessionID)

		tool := workspace.NewGoogleAuthLoginTool(s.configDir)
		execCtx := tools.WithExecutionContext(loginCtx, tools.ExecutionContext{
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
			_ = authHandler.OnAuthFailed(loginCtx, account, fmt.Errorf("%s", errMsg))
		} else if res != nil && strings.Contains(res.Stdout, "already verified") {
			forceCmd := "/login force"
			if account != "" && account != "auto" {
				forceCmd = fmt.Sprintf("/login %s force", account)
			}
			msg := fmt.Sprintf("✅ <b>Google Account Already Verified!</b>\n"+
				"Account <code>%s</code> is already authenticated and active.\n"+
				"<i>Use <code>%s</code> to force re-authentication.</i>",
				html.EscapeString(account), html.EscapeString(forceCmd))
			_, _ = s.client.SendMessage(loginCtx, chatID, msg)
		}
	}()
}

func (s *BotService) checkPendingOAuthCallback(ctx context.Context, chatID int64, text string) bool {
	return s.checkPendingOAuthCallbackTopic(ctx, chatID, 0, text)
}

func (s *BotService) checkPendingOAuthCallbackTopic(ctx context.Context, chatID int64, threadID int, text string) bool {
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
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
