package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"assistant/src/gateway"
	"github.com/google/uuid"
	"golang.org/x/term"
)

// TUIAdapter coordinates an interactive dual-pane terminal user interface.
type TUIAdapter struct {
	gw             *gateway.Gateway
	sessionID      string
	in             io.Reader
	out            io.Writer
	state          *UIState
	engine         *SuggestionEngine
	demuxer        *EventDemuxer
	daemonProvider DaemonProvider
	cancelActive   context.CancelFunc
	renderMu       sync.Mutex
	redrawCh       chan struct{}
}

// NewTUIAdapter instantiates the standalone TUI adapter.
func NewTUIAdapter(gw *gateway.Gateway, in io.Reader, out io.Writer, sessionID string) *TUIAdapter {
	if sessionID == "" {
		sessionID = uuid.NewString()
	}
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}

	state := NewUIState(sessionID)
	demuxer := NewEventDemuxer(state)

	var agents []string
	if gw != nil {
		if catalog, err := gw.GetAgentCatalog(); err == nil {
			for name := range catalog.Agents {
				agents = append(agents, name)
			}
		}
	}
	if len(agents) == 0 {
		agents = []string{"system", "browser", "research", "productivity", "memory", "curiosity"}
	}

	engine := NewSuggestionEngine(agents)

	return &TUIAdapter{
		gw:        gw,
		sessionID: sessionID,
		in:        in,
		out:       out,
		state:     state,
		engine:    engine,
		demuxer:   demuxer,
		redrawCh:  make(chan struct{}, 10),
	}
}

// SetDaemonProvider binds the background daemon supervisor provider to the adapter.
func (a *TUIAdapter) SetDaemonProvider(dp DaemonProvider) {
	a.daemonProvider = dp
}

// StartInteractive launches raw terminal mode and runs the full reactive event loop.
func (a *TUIAdapter) StartInteractive(ctx context.Context) error {
	file, ok := a.in.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return errors.New("tui adapter requires an interactive TTY input")
	}
	fd := int(file.Fd())

	// 1. Enter alternate screen and hide cursor during initial setup
	fmt.Fprint(a.out, "\033[?1049h\033[?25h")

	// 2. Put terminal into raw mode
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("failed to initialize raw terminal mode: %w", err)
	}

	// 3. Guaranteed terminal restore on every possible exit path
	defer func() {
		_ = term.Restore(fd, oldState)
		fmt.Fprint(a.out, "\033[?25h\033[?1049l") // show cursor & leave alt screen
	}()

	// Window resize notification
	sigWin := make(chan os.Signal, 1)
	signal.Notify(sigWin, syscall.SIGWINCH)
	defer signal.Stop(sigWin)

	// Register autonomous watcher consumer
	if a.gw != nil {
		a.gw.RegisterAutonomousConsumer(a.sessionID, func(req gateway.InboundTurnRequest, eventCh <-chan gateway.OutboundEvent) {
			a.consumeTurnStream(ctx, eventCh)
		})
		defer a.gw.UnregisterAutonomousConsumer(a.sessionID)
	}

	a.updateTerminalSize(fd)
	a.triggerRedraw()

	// Redraw worker
	redrawCtx, cancelRedraw := context.WithCancel(ctx)
	defer cancelRedraw()
	go a.redrawLoop(redrawCtx)

	return a.readInputLoop(ctx, fd, sigWin)
}

func (a *TUIAdapter) updateTerminalSize(fd int) {
	w, h, err := term.GetSize(fd)
	if err == nil {
		a.state.mu.Lock()
		a.state.Width = w
		a.state.Height = h
		a.state.mu.Unlock()
	}
}

func (a *TUIAdapter) triggerRedraw() {
	select {
	case a.redrawCh <- struct{}{}:
	default:
	}
}

func (a *TUIAdapter) redrawLoop(ctx context.Context) {
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-a.redrawCh:
			a.drawFrame()
		case <-ticker.C:
			a.state.mu.Lock()
			isGen := a.state.IsGenerating
			a.state.mu.Unlock()
			if isGen {
				a.drawFrame()
			}
		}
	}
}

func (a *TUIAdapter) drawFrame() {
	a.renderMu.Lock()
	defer a.renderMu.Unlock()

	result := RenderScreen(a.state)
	// Draw screen from top-left, then position physical cursor
	cursorSeq := fmt.Sprintf("\033[%d;%dH", result.CursorRow, result.CursorCol)
	fmt.Fprint(a.out, "\033[H"+result.Screen+cursorSeq)
}

func (a *TUIAdapter) readInputLoop(ctx context.Context, fd int, sigWin <-chan os.Signal) error {
	buf := make([]byte, 32)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sigWin:
			a.updateTerminalSize(fd)
			a.triggerRedraw()
		default:
			n, err := a.in.Read(buf)
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			if n > 0 {
				shouldExit := a.handleRawInput(ctx, buf[:n])
				if shouldExit {
					return nil
				}
				a.triggerRedraw()
			}
		}
	}
}

func (a *TUIAdapter) handleRawInput(ctx context.Context, b []byte) (shouldExit bool) {
	// Ctrl+C (0x03)
	if len(b) == 1 && b[0] == 3 {
		if a.cancelActive != nil {
			a.cancelActive()
			a.cancelActive = nil
			a.state.AppendLog("SYS", "User cancelled running turn (Ctrl+C)", false)
			return false
		}
		if len(a.state.InputBuffer) > 0 {
			a.state.InputBuffer = nil
			a.state.CursorPos = 0
			a.state.IsSuggestVisible = false
			return false
		}
		return true // Exit on second Ctrl+C
	}

	// Ctrl+L (0x0C) - Toggle logs pane
	if len(b) == 1 && b[0] == 12 {
		a.state.ShowLogsPane = !a.state.ShowLogsPane
		return false
	}

	// Ctrl+U (0x15) - Clear input line
	if len(b) == 1 && b[0] == 21 {
		a.state.InputBuffer = nil
		a.state.CursorPos = 0
		a.state.IsSuggestVisible = false
		return false
	}

	// Ctrl+W (0x17) - Delete word backwards
	if len(b) == 1 && b[0] == 23 {
		a.deleteWordBackwards()
		return false
	}

	// Escape sequences (Arrows, PageUp, PageDown, Home, End)
	if b[0] == 27 {
		if len(b) == 1 {
			// Lone Esc: dismiss suggestions
			a.state.IsSuggestVisible = false
			return false
		}
		return a.handleEscapeSequence(b)
	}

	// Enter (0x0D or 0x0A)
	if b[0] == 13 || b[0] == 10 {
		return a.handleEnter(ctx)
	}

	// Tab (0x09) - Accept suggestion
	if b[0] == 9 {
		a.acceptCurrentSuggestion()
		return false
	}

	// Backspace (0x7F or 0x08)
	if b[0] == 127 || b[0] == 8 {
		a.handleBackspace()
		return false
	}

	// Normal typed text
	runes := []rune(string(b))
	for _, r := range runes {
		if r >= 32 {
			a.insertRune(r)
		}
	}
	a.updateSuggestions()
	return false
}

func (a *TUIAdapter) handleEscapeSequence(b []byte) bool {
	seq := string(b)
	switch seq {
	case "\033[A": // Up
		if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
			if a.state.SelectedSuggest > 0 {
				a.state.SelectedSuggest--
			}
		} else {
			a.navigateHistory(-1)
		}
	case "\033[B": // Down
		if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
			if a.state.SelectedSuggest < len(a.state.Suggestions)-1 {
				a.state.SelectedSuggest++
			}
		} else {
			a.navigateHistory(1)
		}
	case "\033[C": // Right
		if a.state.CursorPos < len(a.state.InputBuffer) {
			a.state.CursorPos++
			a.updateSuggestions()
		}
	case "\033[D": // Left
		if a.state.CursorPos > 0 {
			a.state.CursorPos--
			a.updateSuggestions()
		}
	case "\033[5~": // Page Up
		a.state.ResponseScroll += 5
	case "\033[6~": // Page Down
		if a.state.ResponseScroll >= 5 {
			a.state.ResponseScroll -= 5
		} else {
			a.state.ResponseScroll = 0
		}
	case "\033[H", "\033[1~": // Home
		a.state.CursorPos = 0
		a.updateSuggestions()
	case "\033[F", "\033[4~": // End
		a.state.CursorPos = len(a.state.InputBuffer)
		a.updateSuggestions()
	case "\033[3~": // Delete
		if a.state.CursorPos < len(a.state.InputBuffer) {
			a.state.InputBuffer = append(a.state.InputBuffer[:a.state.CursorPos], a.state.InputBuffer[a.state.CursorPos+1:]...)
			a.updateSuggestions()
		}
	}
	return false
}

func (a *TUIAdapter) handleEnter(ctx context.Context) (shouldExit bool) {
	if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
		a.acceptCurrentSuggestion()
		return false
	}

	prompt := strings.TrimSpace(string(a.state.InputBuffer))
	if prompt == "" {
		return false
	}

	a.state.ResetInput()

	// Check slash commands
	if strings.HasPrefix(prompt, "/") {
		return a.executeSlashCommand(ctx, prompt)
	}

	// Normal conversational turn
	a.submitTurn(ctx, prompt)
	return false
}

func (a *TUIAdapter) executeSlashCommand(ctx context.Context, cmd string) bool {
	lower := strings.ToLower(cmd)
	switch {
	case lower == "/exit" || lower == "/quit":
		return true

	case lower == "/clear":
		a.state.ClearMessages()
		a.state.AppendLog("SYS", "Conversation view cleared", false)

	case lower == "/status":
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		daemonCount := 0
		if a.daemonProvider != nil {
			daemonCount = len(a.daemonProvider.ListDaemons())
		}
		stat := fmt.Sprintf("Goroutines: %d | Mem: %.2fMB | Daemons: %d",
			runtime.NumGoroutine(), float64(mem.Alloc)/(1024*1024), daemonCount)
		a.state.AppendMessage(RoleSystem, "**System Status:** "+stat)
		a.state.AppendLog("STATUS", stat, false)

	case strings.HasPrefix(lower, "/switch"):
		target := strings.TrimSpace(cmd[len("/switch"):])
		target = strings.TrimPrefix(target, "@")
		if target == "" || target == "auto" {
			target = "manager"
		}
		a.state.ActiveAgent = target
		if a.gw != nil {
			_ = a.gw.SetActiveAgent(a.sessionID, target)
		}
		msg := fmt.Sprintf("Switched active agent targeting to `@%s`", target)
		a.state.AppendMessage(RoleSystem, "**Agent:** "+msg)
		a.state.AppendLog("SYS", msg, false)

	case lower == "/daemons":
		if a.daemonProvider != nil {
			list := a.daemonProvider.ListDaemons()
			var b strings.Builder
			b.WriteString(fmt.Sprintf("**Background Daemons (%d registered):**\n", len(list)))
			for _, d := range list {
				b.WriteString(fmt.Sprintf("- **%s** `[%s]` — %s\n", d.Name, d.State, d.Detail))
			}
			a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
		} else {
			a.state.AppendMessage(RoleSystem, "No daemon provider attached.")
		}

	case lower == "/models":
		a.state.AppendMessage(RoleSystem, "**Active Model:** `"+a.state.AssignedModel+"`")
		a.state.AppendLog("SYS", "Active model assignment: "+a.state.AssignedModel, false)

	case lower == "/curiosity" || strings.HasPrefix(lower, "/curiosity ") || lower == "/audit" || strings.HasPrefix(lower, "/audit "):
		scope := ""
		if strings.HasPrefix(lower, "/curiosity") {
			scope = strings.TrimSpace(cmd[len("/curiosity"):])
		} else {
			scope = strings.TrimSpace(cmd[len("/audit"):])
		}
		a.state.ActiveAgent = "curiosity"
		if a.gw != nil {
			_ = a.gw.SetAgentStatus("curiosity", true)
			_ = a.gw.SetActiveAgent(a.sessionID, "curiosity")
		}
		a.state.AppendLog("SYS", "Entered Curiosity / Audit mode (@curiosity)", false)
		auditPrompt := buildTUICuriosityPrompt(scope)
		a.submitTurn(ctx, auditPrompt)

	case lower == "/help":
		helpMD := strings.Join([]string{
			"### Available Commands",
			"- `/curiosity [scope]` (or `/audit [scope]`) — Enter Curiosity/Audit mode to scan your system & calibrate expectations",
			"- `/status` — Inspect system vitals and memory",
			"- `/switch <name>` — Direct prompt to agent (e.g. `/switch browser`, `/switch curiosity`, `/switch auto`)",
			"- `/daemons` — Inspect background supervisor daemons",
			"- `/models` — Show model assignments",
			"- `/clear` — Clear response window",
			"- `/exit` — Quit assistant",
			"",
			"### Keyboard Shortcuts",
			"- `Tab`: Autocomplete suggestion",
			"- `Ctrl+L`: Toggle Logs pane",
			"- `PgUp` / `PgDn`: Scroll response",
			"- `Ctrl+C`: Cancel / Exit",
		}, "\n")
		a.state.AppendMessage(RoleSystem, helpMD)

	default:
		a.state.AppendMessage(RoleSystem, "Unknown command: `"+cmd+"` (Type `/help` for options)")
	}
	return false
}

func buildTUICuriosityPrompt(scope string) string {
	clean := strings.ToLower(strings.TrimSpace(scope))
	switch clean {
	case "", "full", "all", "deep":
		return "Run Curiosity & System Audit Mode: perform a full read-only audit of my system, hardware, OS/desktop stack, directories, apps, and keybindings; save everything into the Memory Vault (system_info.md, directories.md, bindings.md, suggestions.md); give me tailored workflow suggestions; and check profile gaps so you can ask me concise questions about my personality, requirements, and expectations."
	case "dirs", "dir", "directories", "folders":
		return "Run Curiosity directory audit: scan my home, project, workspace, and config directories, explain what each folder is for, save directories.md to the Memory Vault, and ask me about any ambiguous folders."
	case "apps", "software":
		return "Run Curiosity apps & usage audit: inspect my default apps, GUI apps, running services, installed packages, and frequent CLI commands, update system_info.md in the Memory Vault, and suggest useful workflows."
	case "bindings", "binds", "keybinds", "shortcuts":
		return "Run Curiosity bindings audit: inspect my Hyprland keybindings, Kitty shortcuts, Zsh aliases/bindkeys, DMS configs, and tmux bindings, save bindings.md to the Memory Vault, and explain my shortcut layout."
	case "interview", "profile", "personality", "expectations":
		return "Run Curiosity calibration interview: check my Memory Vault gaps for personality, communication style, requirements, and PC-handling expectations, summarize what you already know, and ask me crisp questions to fill any gaps."
	case "questions", "ask", "curious", "learn":
		return "Run Curiosity question generation: check my Memory Vault and audited system context, retrieve high-priority discovery questions about my devices, tech preferences, and workflows using curiosity_get_questions, and ask me the top questions."
	case "devices", "device":
		return "Run Curiosity device audit: review devices.md in the Memory Vault, check for any uncataloged mobile phones, tablets, secondary machines, or homelab hardware based on installed tools and network hints, and ask me to catalog my device ecosystem."
	case "tech", "preferences", "stacks":
		return "Run Curiosity tech preferences audit: inspect tech_preferences.md, review installed runtimes and package managers, and ask me to define my preferred programming languages, frameworks, package tools, and coding standards."
	default:
		return fmt.Sprintf("Run Curiosity & System Audit Mode focused on: %s. Save verified findings to the Memory Vault and suggest relevant workflows.", scope)
	}
}

func (a *TUIAdapter) submitTurn(ctx context.Context, prompt string) {
	if a.gw == nil {
		a.state.AppendMessage(RoleUser, prompt)
		a.state.AppendMessage(RoleError, "Gateway not attached")
		return
	}

	a.state.AppendMessage(RoleUser, prompt)
	a.state.mu.Lock()
	a.state.ResponseScroll = 0
	a.state.IsGenerating = true
	a.state.mu.Unlock()

	turnCtx, cancel := context.WithCancel(ctx)
	a.cancelActive = cancel

	rawReq := gateway.InboundTurnRequest{
		SessionID: a.sessionID,
		Channel:   gateway.ClientTypeCLI,
		Trigger:   gateway.TriggerInteractive,
		Prompt:    prompt,
	}
	if a.state.ActiveAgent != "" && a.state.ActiveAgent != "manager" {
		rawReq.TargetAgent = a.state.ActiveAgent
	}

	eventCh, _, err := a.gw.SubmitTurn(turnCtx, rawReq)
	if err != nil {
		a.state.mu.Lock()
		a.state.IsGenerating = false
		a.state.mu.Unlock()
		a.state.AppendMessage(RoleError, err.Error())
		a.state.AppendLog("ERROR", err.Error(), true)
		return
	}

	go func() {
		defer cancel()
		a.consumeTurnStream(turnCtx, eventCh)
	}()
}

func (a *TUIAdapter) consumeTurnStream(ctx context.Context, eventCh <-chan gateway.OutboundEvent) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-eventCh:
			if !ok {
				a.state.mu.Lock()
				a.state.IsGenerating = false
				a.state.mu.Unlock()
				a.triggerRedraw()
				return
			}
			a.demuxer.Process(ev)
			a.triggerRedraw()
		}
	}
}

func (a *TUIAdapter) insertRune(r rune) {
	idx := a.state.CursorPos
	a.state.InputBuffer = append(a.state.InputBuffer[:idx], append([]rune{r}, a.state.InputBuffer[idx:]...)...)
	a.state.CursorPos++
}

func (a *TUIAdapter) handleBackspace() {
	if a.state.CursorPos > 0 {
		idx := a.state.CursorPos - 1
		a.state.InputBuffer = append(a.state.InputBuffer[:idx], a.state.InputBuffer[idx+1:]...)
		a.state.CursorPos--
		a.updateSuggestions()
	}
}

func (a *TUIAdapter) deleteWordBackwards() {
	if a.state.CursorPos == 0 {
		return
	}
	start := a.state.CursorPos
	for start > 0 && a.state.InputBuffer[start-1] == ' ' {
		start--
	}
	for start > 0 && a.state.InputBuffer[start-1] != ' ' {
		start--
	}
	a.state.InputBuffer = append(a.state.InputBuffer[:start], a.state.InputBuffer[a.state.CursorPos:]...)
	a.state.CursorPos = start
	a.updateSuggestions()
}

func (a *TUIAdapter) updateSuggestions() {
	matches, prefix, wordStart := a.engine.Query(a.state.InputBuffer, a.state.CursorPos)
	a.state.Suggestions = matches
	a.state.ActivePrefix = prefix
	a.state.ActiveWordStart = wordStart
	a.state.IsSuggestVisible = len(matches) > 0
	if a.state.SelectedSuggest >= len(matches) {
		a.state.SelectedSuggest = 0
	}
}

func (a *TUIAdapter) acceptCurrentSuggestion() {
	if !a.state.IsSuggestVisible || len(a.state.Suggestions) == 0 {
		return
	}
	selected := a.state.Suggestions[a.state.SelectedSuggest]
	start := a.state.ActiveWordStart
	end := a.state.CursorPos

	replacement := []rune(selected.Token + " ")
	newBuf := append(a.state.InputBuffer[:start], append(replacement, a.state.InputBuffer[end:]...)...)

	a.state.InputBuffer = newBuf
	a.state.CursorPos = start + len(replacement)
	a.state.IsSuggestVisible = false
}

func (a *TUIAdapter) navigateHistory(delta int) {
	if len(a.state.History) == 0 {
		return
	}
	newIdx := a.state.HistoryIndex + delta
	if newIdx < 0 {
		newIdx = 0
	}
	if newIdx >= len(a.state.History) {
		a.state.HistoryIndex = len(a.state.History)
		a.state.InputBuffer = nil
		a.state.CursorPos = 0
		return
	}
	a.state.HistoryIndex = newIdx
	// Walk history from newest to oldest
	item := a.state.History[len(a.state.History)-1-newIdx]
	a.state.InputBuffer = []rune(item)
	a.state.CursorPos = len(a.state.InputBuffer)
}
