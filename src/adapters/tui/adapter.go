package tui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"assistant/src/gateway"
	"assistant/src/gateway/watchers/gmail"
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

	turnMu       sync.Mutex
	cancelActive context.CancelFunc
	renderMu     sync.Mutex
	redrawCh     chan struct{}
	inPaste      bool
	voiceEnabled bool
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
			if mgr, ok := catalog.Agents["manager"]; ok && mgr.AssignedModel != "" {
				state.AssignedModel = mgr.AssignedModel
			}
		}
		if active := gw.GetActiveAgent(sessionID); active != "" {
			state.ActiveAgent = active
		}
	}
	if len(agents) == 0 {
		agents = []string{"system", "browser", "research", "productivity", "memory", "curiosity", "config"}
	}

	engine := NewSuggestionEngine(agents)

	a := &TUIAdapter{
		gw:        gw,
		sessionID: sessionID,
		in:        in,
		out:       out,
		state:     state,
		engine:    engine,
		demuxer:   demuxer,
		redrawCh:  make(chan struct{}, 16),
	}
	a.syncAssignedModel()
	return a
}

// SetDaemonProvider binds the background daemon supervisor provider to the adapter.
func (a *TUIAdapter) SetDaemonProvider(dp DaemonProvider) {
	a.daemonProvider = dp
}

// SetVoiceEnabled enables or disables automatic local TTS playback of final turn responses.
func (a *TUIAdapter) SetVoiceEnabled(enabled bool) {
	a.turnMu.Lock()
	defer a.turnMu.Unlock()
	a.voiceEnabled = enabled
}

// IsVoiceEnabled reports whether automatic TTS playback is active.
func (a *TUIAdapter) IsVoiceEnabled() bool {
	a.turnMu.Lock()
	defer a.turnMu.Unlock()
	return a.voiceEnabled
}

// StartInteractive launches raw terminal mode and runs the full reactive event loop.
func (a *TUIAdapter) StartInteractive(ctx context.Context) error {
	file, ok := a.in.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return errors.New("tui adapter requires an interactive TTY input")
	}
	fd := int(file.Fd())

	// Put terminal into raw mode first so we know terminal state can be managed cleanly.
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("failed to initialize raw terminal mode: %w", err)
	}

	// Enter alternate screen, clear screen, enable bracketed paste, show cursor.
	fmt.Fprint(a.out, "\033[?1049h\033[2J\033[H\033[?2004h\033[?25h")

	// Guaranteed terminal restore on every exit path.
	defer func() {
		fmt.Fprint(a.out, "\033[?2004l\033[?25h\033[?1049l")
		_ = term.Restore(fd, oldState)
	}()

	// Capture stderr writes (e.g. background Gmail watcher or MCP warnings) into the Logs pane
	// so they never corrupt the alternate screen.
	restoreStderr := a.captureStderr()
	defer restoreStderr()

	if a.daemonProvider != nil {
		for _, d := range a.daemonProvider.ListDaemons() {
			if d.Name == "gmail-watcher" {
				isErr := d.State == "STOPPED" || d.State == "DISABLED"
				a.state.AppendLog("WATCHER", fmt.Sprintf("%s [%s] — %s", d.Name, d.State, d.Detail), isErr)
			}
		}
	}

	sigWin := make(chan os.Signal, 2)
	signal.Notify(sigWin, syscall.SIGWINCH)
	defer signal.Stop(sigWin)

	if a.gw != nil {
		a.gw.RegisterAutonomousConsumer(a.sessionID, func(req gateway.InboundTurnRequest, eventCh <-chan gateway.OutboundEvent) {
			a.refreshInterceptedMails()
			a.state.AppendLog("WATCHER", "Autonomous inbound turn triggered", false)
			a.triggerRedraw()
			a.consumeTurnStream(ctx, eventCh, req.Prompt)
		})
		defer a.gw.UnregisterAutonomousConsumer(a.sessionID)
	}

	a.updateTerminalSize(fd)
	a.triggerRedraw()

	redrawCtx, cancelRedraw := context.WithCancel(ctx)
	defer cancelRedraw()
	go a.redrawLoop(redrawCtx)

	return a.readInputLoop(ctx, fd, sigWin)
}

func (a *TUIAdapter) captureStderr() func() {
	outFile, isFile := a.out.(*os.File)
	if !isFile || outFile != os.Stdout || !term.IsTerminal(int(outFile.Fd())) {
		return func() {}
	}

	origStderr := os.Stderr
	origFd, err := syscall.Dup(int(origStderr.Fd()))
	if err != nil {
		return func() {}
	}

	rPipe, wPipe, err := os.Pipe()
	if err != nil {
		_ = syscall.Close(origFd)
		return func() {}
	}

	if err := syscall.Dup2(int(wPipe.Fd()), int(origStderr.Fd())); err != nil {
		_ = rPipe.Close()
		_ = wPipe.Close()
		_ = syscall.Close(origFd)
		return func() {}
	}

	os.Stderr = wPipe
	log.SetOutput(wPipe)

	done := make(chan struct{})
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(rPipe)
		scanner.Buffer(make([]byte, 4096), 64*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			lower := strings.ToLower(line)
			isErr := strings.Contains(lower, "error") ||
				strings.Contains(lower, "failed") ||
				strings.Contains(lower, "expired") ||
				strings.Contains(lower, "revoked") ||
				strings.Contains(lower, "warning") ||
				strings.Contains(line, "⚠️")
			a.state.AppendLog("STDERR", line, isErr)
			a.triggerRedraw()
		}
	}()

	return func() {
		_ = syscall.Dup2(origFd, int(origStderr.Fd()))
		_ = syscall.Close(origFd)
		os.Stderr = origStderr
		log.SetOutput(origStderr)
		_ = wPipe.Close()
		_ = rPipe.Close()
		<-done
	}
}

func (a *TUIAdapter) syncAssignedModel() {
	if a.gw == nil {
		return
	}
	catalog, err := a.gw.GetAgentCatalog()
	if err != nil || catalog == nil {
		return
	}
	a.state.mu.Lock()
	target := a.state.ActiveAgent
	if target == "" || target == "auto" {
		target = "manager"
	}
	if ag, ok := catalog.Agents[target]; ok && ag.AssignedModel != "" {
		a.state.AssignedModel = ag.AssignedModel
	}
	a.state.mu.Unlock()
}

func (a *TUIAdapter) updateTerminalSize(fd int) {
	w, h, err := term.GetSize(fd)
	if err == nil && w > 0 && h > 0 {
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
	ticker := time.NewTicker(90 * time.Millisecond)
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
			if isGen {
				a.state.SpinnerTick++
			}
			a.state.mu.Unlock()
			if isGen {
				a.drawFrame()
			}
		}
	}
}

func formatRawFrame(result ViewResult) string {
	normalized := strings.ReplaceAll(result.Screen, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var sb strings.Builder
	// Synchronized output start + cursor home
	sb.WriteString("\033[?2026h\033[H")
	for i, line := range lines {
		sb.WriteString(line)
		sb.WriteString("\033[K")
		if i < len(lines)-1 {
			sb.WriteString("\r\n")
		}
	}
	sb.WriteString(fmt.Sprintf("\033[%d;%dH\033[?2026l", result.CursorRow, result.CursorCol))
	return sb.String()
}

func (a *TUIAdapter) drawFrame() {
	a.renderMu.Lock()
	defer a.renderMu.Unlock()

	result := RenderScreen(a.state)
	fmt.Fprint(a.out, formatRawFrame(result))
}

type inputChunk struct {
	data []byte
	err  error
}

func (a *TUIAdapter) readInputLoop(ctx context.Context, fd int, sigWin <-chan os.Signal) error {
	ch := make(chan inputChunk, 16)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := a.in.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				select {
				case ch <- inputChunk{data: cp}:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				select {
				case ch <- inputChunk{err: err}:
				case <-ctx.Done():
				}
				return
			}
		}
	}()

	var pending []byte
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sigWin:
			a.updateTerminalSize(fd)
			a.renderMu.Lock()
			fmt.Fprint(a.out, "\033[2J")
			a.renderMu.Unlock()
			a.triggerRedraw()
		case chunk := <-ch:
			if len(chunk.data) > 0 {
				pending = append(pending, chunk.data...)
				var shouldExit bool
				pending, shouldExit = a.processInputBuffer(ctx, pending)
				a.triggerRedraw()
				if shouldExit {
					return nil
				}
			}
			if chunk.err != nil {
				if errors.Is(chunk.err, io.EOF) {
					return nil
				}
				return chunk.err
			}
		}
	}
}

// processInputBuffer consumes complete escape sequences and UTF-8 runes from buf,
// returning any incomplete trailing bytes to be completed on the next read.
func (a *TUIAdapter) processInputBuffer(ctx context.Context, buf []byte) ([]byte, bool) {
	i := 0
	for i < len(buf) {
		b := buf[i]

		// Handle ESC-prefixed sequences
		if b == 27 {
			if i+1 >= len(buf) {
				// Lone ESC at end of buffer: treat as Esc key
				a.handleEscapeKey(ctx)
				i++
				continue
			}

			next := buf[i+1]
			if next == '[' {
				// CSI sequence: \033[ ... <final byte 0x40..0x7E>
				end := i + 2
				for end < len(buf) && (buf[end] < 0x40 || buf[end] > 0x7E) {
					end++
				}
				if end >= len(buf) {
					// Incomplete CSI sequence; wait for more bytes unless absurdly long
					if len(buf)-i < 32 {
						return buf[i:], false
					}
					i += 2
					continue
				}
				seq := string(buf[i : end+1])
				a.handleCSISequence(seq)
				i = end + 1
				continue
			}

			if next == 'O' {
				// SS3 sequence: \033O<char>
				if i+2 >= len(buf) {
					return buf[i:], false
				}
				a.handleSS3Sequence(string(buf[i : i+3]))
				i += 3
				continue
			}

			// Alt+<key> or unknown 2-byte ESC sequence
			if next == 127 || next == 8 {
				a.deleteWordBackwards()
			}
			i += 2
			continue
		}

		// Bracketed paste mode ignores control submission and inserts text cleanly
		if a.inPaste {
			if b == '\r' || b == '\n' {
				// Normalize CRLF inside paste to single newline
				if b == '\r' && i+1 < len(buf) && buf[i+1] == '\n' {
					i++
				}
				a.insertRune('\n')
				i++
				continue
			}
		}

		// Control characters
		switch b {
		case 3: // Ctrl+C
			if a.handleCtrlC() {
				return nil, true
			}
			i++
			continue
		case 4: // Ctrl+D
			a.state.mu.Lock()
			empty := len(a.state.InputBuffer) == 0
			a.state.mu.Unlock()
			if empty {
				return nil, true
			}
			i++
			continue
		case 5: // Ctrl+E - Toggle Intercepted Mails viewer
			a.toggleMailsPane()
			i++
			continue
		case 12: // Ctrl+L - Toggle Logs pane
			a.state.mu.Lock()
			a.state.ShowLogsPane = !a.state.ShowLogsPane
			if !a.state.ShowLogsPane {
				a.state.Focus = FocusConversation
			}
			a.state.mu.Unlock()
			i++
			continue
		case 20: // Ctrl+T - Switch scroll focus between Conversation and Logs
			a.state.mu.Lock()
			if a.state.ShowLogsPane && a.state.Width >= 100 {
				if a.state.Focus == FocusConversation {
					a.state.Focus = FocusLogs
				} else {
					a.state.Focus = FocusConversation
				}
			}
			a.state.mu.Unlock()
			i++
			continue
		case 21: // Ctrl+U - Clear input line
			a.state.mu.Lock()
			a.state.InputBuffer = nil
			a.state.CursorPos = 0
			a.state.IsSuggestVisible = false
			a.state.SuggestNavigated = false
			a.state.mu.Unlock()
			i++
			continue
		case 23: // Ctrl+W - Delete word backwards
			a.deleteWordBackwards()
			i++
			continue
		case 13, 10: // Enter
			if b == 13 && i+1 < len(buf) && buf[i+1] == 10 {
				i++
			}
			if a.handleEnter(ctx) {
				return nil, true
			}
			i++
			continue
		case 9: // Tab
			a.acceptCurrentSuggestion()
			i++
			continue
		case 127, 8: // Backspace
			a.handleBackspace()
			i++
			continue
		}

		if b < 32 {
			i++
			continue
		}

		// UTF-8 rune
		if !utf8.FullRune(buf[i:]) {
			return buf[i:], false
		}
		r, size := utf8.DecodeRune(buf[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		if a.tryHandleHITLHotkey(ctx, r) {
			i += size
			continue
		}
		a.insertRune(r)
		a.updateSuggestions()
		i += size
	}

	return nil, false
}

func (a *TUIAdapter) handleCtrlC() bool {
	a.turnMu.Lock()
	cancel := a.cancelActive
	a.cancelActive = nil
	a.turnMu.Unlock()

	if cancel != nil {
		cancel()
		a.state.mu.Lock()
		a.state.IsGenerating = false
		if a.state.PendingHITL != nil && a.state.PendingHITL.RequiresSecret {
			a.state.resetSecretInputLocked()
		}
		a.state.PendingHITL = nil
		a.state.StatusMessage = ""
		a.state.mu.Unlock()
		a.state.AppendLog("SYS", "User cancelled running turn (Ctrl+C)", false)
		return false
	}

	a.state.mu.Lock()
	hasInput := len(a.state.InputBuffer) > 0
	if hasInput {
		clear(a.state.InputBuffer)
		a.state.InputBuffer = nil
		a.state.CursorPos = 0
		a.state.IsSuggestVisible = false
		a.state.SuggestNavigated = false
	}
	a.state.mu.Unlock()
	if hasInput {
		return false
	}
	return true
}

func (a *TUIAdapter) handleEscapeKey(ctx context.Context) {
	a.state.mu.Lock()
	pending := a.state.PendingHITL
	if pending != nil && pending.RequiresSecret {
		a.state.PendingHITL = nil
		a.state.resetSecretInputLocked()
		a.state.mu.Unlock()
		a.submitHITLResponse(ctx, pending, false, "")
		return
	}
	if a.state.IsSuggestVisible {
		a.state.IsSuggestVisible = false
		a.state.SuggestNavigated = false
		a.state.mu.Unlock()
		return
	}
	if a.state.ShowMailsPane {
		a.state.ShowMailsPane = false
	}
	a.state.mu.Unlock()
}

func (a *TUIAdapter) handleCSISequence(seq string) {
	switch seq {
	case "\033[200~":
		a.inPaste = true
	case "\033[201~":
		a.inPaste = false
	case "\033[A": // Up
		a.state.mu.Lock()
		if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
			if a.state.SelectedSuggest > 0 {
				a.state.SelectedSuggest--
			}
			a.state.SuggestNavigated = true
			a.state.mu.Unlock()
		} else if a.state.ShowMailsPane {
			a.state.mu.Unlock()
			a.moveMailSelection(-1)
		} else {
			a.state.mu.Unlock()
			a.navigateHistory(-1)
		}
	case "\033[B": // Down
		a.state.mu.Lock()
		if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
			if a.state.SelectedSuggest < len(a.state.Suggestions)-1 {
				a.state.SelectedSuggest++
			}
			a.state.SuggestNavigated = true
			a.state.mu.Unlock()
		} else if a.state.ShowMailsPane {
			a.state.mu.Unlock()
			a.moveMailSelection(1)
		} else {
			a.state.mu.Unlock()
			a.navigateHistory(1)
		}
	case "\033[C": // Right
		a.state.mu.Lock()
		if a.state.CursorPos < len(a.state.InputBuffer) {
			a.state.CursorPos++
		}
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033[D": // Left
		a.state.mu.Lock()
		if a.state.CursorPos > 0 {
			a.state.CursorPos--
		}
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033[Z": // Shift+Tab: switch focus
		a.state.mu.Lock()
		if a.state.ShowLogsPane && a.state.Width >= 100 {
			if a.state.Focus == FocusConversation {
				a.state.Focus = FocusLogs
			} else {
				a.state.Focus = FocusConversation
			}
		}
		a.state.mu.Unlock()
	case "\033[5~": // Page Up (focused pane)
		a.scrollFocusedPane(5)
	case "\033[6~": // Page Down (focused pane)
		a.scrollFocusedPane(-5)
	case "\033[5;2~", "\033[5;5~": // Shift/Ctrl+PgUp: scroll logs up
		a.scrollLogsPane(5)
	case "\033[6;2~", "\033[6;5~": // Shift/Ctrl+PgDn: scroll logs down
		a.scrollLogsPane(-5)
	case "\033[H", "\033[1~": // Home
		a.state.mu.Lock()
		a.state.CursorPos = 0
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033[F", "\033[4~": // End
		a.state.mu.Lock()
		a.state.CursorPos = len(a.state.InputBuffer)
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033[3~": // Delete
		a.state.mu.Lock()
		if a.state.CursorPos < len(a.state.InputBuffer) {
			idx := a.state.CursorPos
			newBuf := make([]rune, 0, len(a.state.InputBuffer)-1)
			newBuf = append(newBuf, a.state.InputBuffer[:idx]...)
			newBuf = append(newBuf, a.state.InputBuffer[idx+1:]...)
			a.state.InputBuffer = newBuf
		}
		a.state.mu.Unlock()
		a.updateSuggestions()
	}
}

func (a *TUIAdapter) handleSS3Sequence(seq string) {
	switch seq {
	case "\033OH":
		a.state.mu.Lock()
		a.state.CursorPos = 0
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033OF":
		a.state.mu.Lock()
		a.state.CursorPos = len(a.state.InputBuffer)
		a.state.mu.Unlock()
		a.updateSuggestions()
	}
}

func (a *TUIAdapter) scrollFocusedPane(delta int) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	if a.state.ShowMailsPane {
		a.state.MailDetailScroll += delta
		if a.state.MailDetailScroll < 0 {
			a.state.MailDetailScroll = 0
		}
		if a.state.MaxMailDetailScroll > 0 && a.state.MailDetailScroll > a.state.MaxMailDetailScroll {
			a.state.MailDetailScroll = a.state.MaxMailDetailScroll
		}
		return
	}
	if a.state.Focus == FocusLogs && a.state.ShowLogsPane && a.state.Width >= 100 {
		a.state.LogsScroll += delta
		if a.state.LogsScroll < 0 {
			a.state.LogsScroll = 0
		}
		if a.state.MaxLogsScroll > 0 && a.state.LogsScroll > a.state.MaxLogsScroll {
			a.state.LogsScroll = a.state.MaxLogsScroll
		}
		return
	}
	a.state.ResponseScroll += delta
	if a.state.ResponseScroll < 0 {
		a.state.ResponseScroll = 0
	}
	if a.state.MaxResponseScroll > 0 && a.state.ResponseScroll > a.state.MaxResponseScroll {
		a.state.ResponseScroll = a.state.MaxResponseScroll
	}
}

func (a *TUIAdapter) scrollLogsPane(delta int) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	a.state.LogsScroll += delta
	if a.state.LogsScroll < 0 {
		a.state.LogsScroll = 0
	}
	if a.state.MaxLogsScroll > 0 && a.state.LogsScroll > a.state.MaxLogsScroll {
		a.state.LogsScroll = a.state.MaxLogsScroll
	}
}

func (a *TUIAdapter) tryHandleHITLHotkey(ctx context.Context, r rune) bool {
	a.state.mu.Lock()
	pending := a.state.PendingHITL
	emptyInput := len(a.state.InputBuffer) == 0
	if pending == nil || pending.RequiresSecret || !emptyInput {
		a.state.mu.Unlock()
		return false
	}
	var decided bool
	var approved bool
	switch r {
	case 'y', 'Y':
		decided = true
		approved = true
	case 'n', 'N':
		decided = true
		approved = false
	}
	if !decided {
		a.state.mu.Unlock()
		return false
	}
	a.state.PendingHITL = nil
	a.state.mu.Unlock()

	a.submitHITLResponse(ctx, pending, approved, "")
	return true
}

func (a *TUIAdapter) submitHITLResponse(ctx context.Context, pending *gateway.HITLApprovalPrompt, approved bool, secret string) {
	if pending == nil || a.gw == nil {
		return
	}
	verb := "DENIED"
	if approved {
		verb = "APPROVED"
	}
	a.state.AppendLog("APPROVAL", fmt.Sprintf("%s %s", verb, pending.ToolName), !approved)

	go func() {
		err := a.gw.RespondHITL(ctx, gateway.HITLResponse{
			RequestID:   pending.RequestID,
			SessionID:   a.sessionID,
			Approved:    approved,
			Secret:      secret,
			RespondedAt: time.Now().UTC(),
		})
		if err != nil {
			a.state.AppendLog("ERROR", fmt.Sprintf("Failed to submit approval: %v", err), true)
			a.triggerRedraw()
		}
	}()
}

func (a *TUIAdapter) handleEnter(ctx context.Context) (shouldExit bool) {
	a.state.mu.Lock()
	pending := a.state.PendingHITL
	if pending != nil && pending.RequiresSecret {
		secret := string(a.state.InputBuffer)
		if secret == "" {
			a.state.mu.Unlock()
			return false
		}
		a.state.resetSecretInputLocked()
		a.state.PendingHITL = nil
		a.state.mu.Unlock()
		a.submitHITLResponse(ctx, pending, true, secret)
		return false
	}
	if pending != nil && len(a.state.InputBuffer) == 0 {
		a.state.PendingHITL = nil
		a.state.mu.Unlock()
		a.submitHITLResponse(ctx, pending, true, "")
		return false
	}

	if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
		sel := a.state.Suggestions[a.state.SelectedSuggest]
		exactMatch := strings.EqualFold(a.state.ActivePrefix, sel.Token)
		if a.state.SuggestNavigated || !exactMatch {
			a.state.mu.Unlock()
			a.acceptCurrentSuggestion()
			return false
		}
	}

	prompt := strings.TrimSpace(string(a.state.InputBuffer))
	if prompt == "" {
		a.state.mu.Unlock()
		return false
	}
	a.state.resetInputLocked()
	a.state.mu.Unlock()

	if pending != nil {
		lower := strings.ToLower(prompt)
		if lower == "y" || lower == "yes" {
			a.state.mu.Lock()
			a.state.PendingHITL = nil
			a.state.mu.Unlock()
			a.submitHITLResponse(ctx, pending, true, "")
			return false
		}
		if lower == "n" || lower == "no" {
			a.state.mu.Lock()
			a.state.PendingHITL = nil
			a.state.mu.Unlock()
			a.submitHITLResponse(ctx, pending, false, "")
			return false
		}
	}

	if strings.HasPrefix(prompt, "/") {
		return a.executeSlashCommand(ctx, prompt)
	}

	a.submitTurn(ctx, prompt)
	return false
}

func (a *TUIAdapter) executeSlashCommand(ctx context.Context, cmd string) bool {
	trimmed := strings.TrimSpace(cmd)
	lower := strings.ToLower(trimmed)

	switch {
	case lower == "/exit" || lower == "/quit":
		return true

	case lower == "/clear":
		a.state.ClearMessages()
		a.state.AppendLog("SYS", "Conversation viewport cleared", false)

	case lower == "/session":
		a.state.mu.Lock()
		agent := a.state.ActiveAgent
		model := a.state.AssignedModel
		a.state.mu.Unlock()
		a.state.AppendMessage(RoleSystem, fmt.Sprintf("**Active Session:** `%s` · Agent: `@%s` · Model: `%s`", a.sessionID, agent, model))

	case lower == "/checkpoint":
		a.state.AppendMessage(RoleSystem, "Session snapshot saved for `"+a.sessionID+"`.")
		a.state.AppendLog("SYS", "Checkpoint saved", false)

	case lower == "/status":
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		daemonCount := 0
		if a.daemonProvider != nil {
			daemonCount = len(a.daemonProvider.ListDaemons())
		}
		stat := fmt.Sprintf("Goroutines: %d | Mem: %.2f MB | Daemons: %d",
			runtime.NumGoroutine(), float64(mem.Alloc)/(1024*1024), daemonCount)
		a.state.AppendMessage(RoleSystem, "**System Status:** "+stat)
		a.state.AppendLog("STATUS", stat, false)

	case lower == "/daemons" || lower == "/daemon" || lower == "/daemon list" || lower == "/daemon status":
		if a.daemonProvider != nil {
			list := a.daemonProvider.ListDaemons()
			var b strings.Builder
			b.WriteString(fmt.Sprintf("**Background Daemons (%d registered):**\n", len(list)))
			for _, d := range list {
				b.WriteString(fmt.Sprintf("- **%s** `[%s]` — %s\n", d.Name, d.State, d.Detail))
			}
			b.WriteString("\nControls: `/daemon start <name>`, `/daemon stop <name>`, `/daemon restart <name>`")
			a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
		} else {
			a.state.AppendMessage(RoleSystem, "No daemon provider attached.")
		}

	case lower == "/mails" || lower == "/mail" || lower == "/inbox" || lower == "/daemon mails":
		a.openMailsPane()

	case lower == "/mails close" || lower == "/mail close":
		a.state.mu.Lock()
		a.state.ShowMailsPane = false
		a.state.mu.Unlock()

	case lower == "/mails list" || lower == "/mail list":
		a.handleMailsListCommand()

	case strings.HasPrefix(lower, "/daemon restart "):
		a.handleDaemonAction(ctx, "restart", strings.TrimSpace(trimmed[len("/daemon restart "):]))
	case strings.HasPrefix(lower, "/daemon stop "):
		a.handleDaemonAction(ctx, "stop", strings.TrimSpace(trimmed[len("/daemon stop "):]))
	case strings.HasPrefix(lower, "/daemon start "):
		a.handleDaemonAction(ctx, "start", strings.TrimSpace(trimmed[len("/daemon start "):]))

	case lower == "/agents" || lower == "/agent list":
		a.handleAgentsListCommand()

	case lower == "/switch" || strings.HasPrefix(lower, "/switch ") || strings.HasPrefix(lower, "/agent switch "):
		var target string
		if strings.HasPrefix(lower, "/switch ") {
			target = strings.TrimSpace(trimmed[len("/switch "):])
		} else if strings.HasPrefix(lower, "/agent switch ") {
			target = strings.TrimSpace(trimmed[len("/agent switch "):])
		}
		a.handleSwitchAgent(target)

	case strings.HasPrefix(lower, "/agent enable "):
		a.handleAgentToggle(strings.TrimSpace(trimmed[len("/agent enable "):]), true)

	case strings.HasPrefix(lower, "/agent disable "):
		a.handleAgentToggle(strings.TrimSpace(trimmed[len("/agent disable "):]), false)

	case strings.HasPrefix(lower, "/agent model ") || strings.HasPrefix(lower, "/model set "):
		var argStr string
		if strings.HasPrefix(lower, "/agent model ") {
			argStr = strings.TrimSpace(trimmed[len("/agent model "):])
		} else {
			argStr = strings.TrimSpace(trimmed[len("/model set "):])
		}
		a.handleAgentSetModel(argStr)

	case lower == "/models" || lower == "/model list":
		a.handleModelsListCommand(ctx)

	case lower == "/personas" || lower == "/persona list":
		a.handlePersonasCommand("")

	case lower == "/persona" || strings.HasPrefix(lower, "/persona "):
		target := ""
		if strings.HasPrefix(lower, "/persona ") {
			target = strings.TrimSpace(trimmed[len("/persona "):])
		}
		a.handlePersonasCommand(target)

	case lower == "/voice" || strings.HasPrefix(lower, "/voice "):
		arg := ""
		if strings.HasPrefix(lower, "/voice ") {
			arg = strings.TrimSpace(trimmed[len("/voice "):])
		}
		a.handleVoiceCommand(arg)

	case lower == "/curiosity" || strings.HasPrefix(lower, "/curiosity ") || lower == "/audit" || strings.HasPrefix(lower, "/audit "):
		scope := ""
		if strings.HasPrefix(lower, "/curiosity") {
			scope = strings.TrimSpace(trimmed[len("/curiosity"):])
		} else {
			scope = strings.TrimSpace(trimmed[len("/audit"):])
		}
		if a.gw != nil {
			_ = a.gw.SetAgentStatus("curiosity", true)
			if err := a.gw.SetActiveAgent(a.sessionID, "curiosity"); err != nil {
				a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to enter curiosity mode: %v", err))
				a.state.AppendLog("ERROR", err.Error(), true)
				return false
			}
		}
		a.state.mu.Lock()
		a.state.ActiveAgent = "curiosity"
		a.state.mu.Unlock()
		a.syncAssignedModel()
		a.state.AppendLog("SYS", "Entered Curiosity / Audit mode (@curiosity)", false)
		a.submitTurn(ctx, buildTUICuriosityPrompt(scope))

	case lower == "/help":
		helpMD := strings.Join([]string{
			"### Commands",
			"- `/help` — Show commands and shortcuts",
			"- `/status` — System vitals and memory usage",
			"- `/session` — Active session ID, agent, and model",
			"- `/agents` — List registered agents and models",
			"- `/switch <agent>` — Focus on agent (`browser`, `system`, `curiosity`, `config`, `auto`)",
			"- `/agent model <id> <model>` — Assign model for an agent",
			"- `/models` — Fetch available Google GenAI models",
			"- `/persona [name]` · `/personas` — View or switch active persona (`current`, `buddy`, `companion`)",
			"- `/voice [on|off|toggle|kokoro|piper]` — Toggle auto-speak for final responses",
			"- `/daemons` · `/daemon start|stop|restart <name>` — Manage daemons",
			"- `/mails` (or `Ctrl+E`) — View emails intercepted by the Gmail watcher daemon",
			"- `/curiosity [scope]` (or `/audit [scope]`) — Run system audit & calibration",
			"- `/clear` — Clear conversation pane",
			"- `/exit` · `/quit` — Quit TUI",
			"",
			"### Keybindings",
			"- `Tab` — Autocomplete command or `@agent`",
			"- `Ctrl+E` — Toggle Intercepted Mails viewer",
			"- `Ctrl+L` — Toggle Telemetry & Logs pane",
			"- `Ctrl+T` or `Shift+Tab` — Switch scroll focus (Conversation / Logs)",
			"- `PgUp` / `PgDn` — Scroll focused pane (`Shift+PgUp/Dn` scrolls Logs)",
			"- `Ctrl+U` / `Ctrl+W` — Clear line / delete previous word",
			"- `Ctrl+C` — Cancel active turn, clear input, or exit",
		}, "\n")
		a.state.AppendMessage(RoleSystem, helpMD)

	default:
		a.state.AppendMessage(RoleSystem, "Unknown command: `"+trimmed+"` (Type `/help` for options)")
	}
	return false
}

func (a *TUIAdapter) handlePersonasCommand(target string) {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	clean := strings.ToLower(strings.TrimSpace(target))
	if clean != "" {
		chosen, err := a.gw.SetActivePersona(clean)
		if err != nil {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to switch persona: %v", err))
			return
		}
		a.state.AppendMessage(RoleSystem, fmt.Sprintf("Switched active persona to **`%s`** (%s) — live on next turn.", chosen.ID, chosen.Description))
		a.state.AppendLog("SYS", fmt.Sprintf("Switched persona to %s", chosen.ID), false)
		return
	}

	personas, activeID, err := a.gw.ListPersonas()
	if err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to load personas: %v", err))
		return
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("### Assistant Personas (Active: `%s`)\n", activeID))
	for _, p := range personas {
		tag := ""
		if p.Active {
			tag = " *(active)*"
		}
		b.WriteString(fmt.Sprintf("- **`%s`**%s — %s\n", p.ID, tag, p.Description))
	}
	b.WriteString("\nSwitch anytime: `/persona <name>`")
	a.state.AppendMessage(RoleSystem, b.String())
}

func (a *TUIAdapter) handleVoiceCommand(arg string) {
	action, engine, err := gateway.ParseVoiceCommand(arg)
	if err != nil {
		a.state.AppendMessage(RoleError, err.Error())
		return
	}

	a.turnMu.Lock()
	switch action {
	case "on":
		a.voiceEnabled = true
	case "off":
		a.voiceEnabled = false
	case "toggle":
		a.voiceEnabled = !a.voiceEnabled
	case "engine":
		if a.gw == nil {
			a.turnMu.Unlock()
			a.state.AppendMessage(RoleError, "Gateway not attached.")
			return
		}
		if _, updErr := a.gw.UpdateSpeechConfig(gateway.SpeechConfigUpdate{Engine: &engine}); updErr != nil {
			a.turnMu.Unlock()
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to update speech engine: %v", updErr))
			return
		}
		a.voiceEnabled = true
	}
	enabled := a.voiceEnabled
	a.turnMu.Unlock()

	status := "OFF"
	if enabled {
		status = "ON"
	}
	cfgInfo := ""
	if a.gw != nil {
		if cfg, cfgErr := a.gw.GetSpeechConfig(); cfgErr == nil {
			voice := cfg.VoiceKokoro
			if cfg.Engine == "piper" {
				voice = cfg.VoicePiper
			}
			cfgInfo = fmt.Sprintf(" (`%s` · `%s` · %.1fx)", cfg.Engine, voice, cfg.Speed)
		}
	}
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Auto-speak final responses: **%s**%s", status, cfgInfo))
	a.state.AppendLog("VOICE", fmt.Sprintf("Auto-speak %s%s", status, cfgInfo), false)
}

func (a *TUIAdapter) refreshInterceptedMails() int {
	var items []gmail.InterceptedEmail
	if provider, ok := a.daemonProvider.(InterceptedMailProvider); ok && provider != nil {
		items = provider.InterceptedEmails()
	}
	a.state.SetMailItems(items)
	return len(items)
}

func (a *TUIAdapter) openMailsPane() {
	count := a.refreshInterceptedMails()
	a.state.mu.Lock()
	a.state.ShowMailsPane = true
	a.state.MailDetailScroll = 0
	a.state.mu.Unlock()
	a.state.AppendLog("WATCHER", fmt.Sprintf("Opened intercepted mails viewer (%d item(s))", count), false)
}

func (a *TUIAdapter) toggleMailsPane() {
	a.state.mu.Lock()
	currentlyOpen := a.state.ShowMailsPane
	if currentlyOpen {
		a.state.ShowMailsPane = false
		a.state.mu.Unlock()
		return
	}
	a.state.mu.Unlock()
	a.openMailsPane()
}

func (a *TUIAdapter) moveMailSelection(delta int) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	if len(a.state.MailItems) == 0 {
		return
	}
	next := a.state.SelectedMail + delta
	if next < 0 {
		next = 0
	}
	if next >= len(a.state.MailItems) {
		next = len(a.state.MailItems) - 1
	}
	if next != a.state.SelectedMail {
		a.state.SelectedMail = next
		a.state.MailDetailScroll = 0
	}
}

func (a *TUIAdapter) handleMailsListCommand() {
	a.refreshInterceptedMails()
	a.state.mu.Lock()
	items := append([]gmail.InterceptedEmail(nil), a.state.MailItems...)
	a.state.mu.Unlock()

	if len(items) == 0 {
		a.state.AppendMessage(RoleSystem, "No emails intercepted yet by the Gmail watcher daemon.")
		return
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("**Intercepted Mails (%d):**\n", len(items)))
	for i, item := range items {
		ts := item.InterceptedAt
		if ts.IsZero() {
			ts = item.Date
		}
		kind := "EXT"
		if item.SelfMail {
			kind = "SELF"
		}
		subj := strings.TrimSpace(item.Subject)
		if subj == "" {
			subj = "(No Subject)"
		}
		b.WriteString(fmt.Sprintf("%d. `[%s]` `%s` **%s** — %s (`%s`)\n",
			i+1, kind, ts.Local().Format("15:04"), item.From, subj, item.Account))
	}
	b.WriteString("\nUse `/mails` or `Ctrl+E` to open the interactive mail viewer.")
	a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
}

func (a *TUIAdapter) handleDaemonAction(ctx context.Context, action, name string) {
	if a.daemonProvider == nil {
		a.state.AppendMessage(RoleError, "No daemon provider attached.")
		return
	}
	var err error
	switch action {
	case "start":
		err = a.daemonProvider.StartDaemon(ctx, name)
	case "stop":
		err = a.daemonProvider.StopDaemon(ctx, name)
	case "restart":
		err = a.daemonProvider.RestartDaemon(ctx, name)
	}
	if err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to %s daemon `%s`: %v", action, name, err))
		return
	}
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Daemon `%s` %sed successfully.", name, action))
}

func (a *TUIAdapter) handleAgentsListCommand() {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	catalog, err := a.gw.GetAgentCatalog()
	if err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to load agent catalog: %v", err))
		return
	}
	keys := make([]string, 0, len(catalog.Agents))
	for k := range catalog.Agents {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(fmt.Sprintf("**Registered Agents (%d total, %d active):**\n", catalog.TotalAgents, catalog.ActiveAgents))
	for _, k := range keys {
		ag := catalog.Agents[k]
		stateStr := "active"
		if !ag.Enabled {
			stateStr = "disabled"
		}
		b.WriteString(fmt.Sprintf("- `@%s` `[%s]` · model: `%s`\n", ag.Identifier, stateStr, ag.AssignedModel))
	}
	a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
}

func (a *TUIAdapter) handleSwitchAgent(target string) {
	clean := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(target), "@"))
	if clean == "" {
		a.state.mu.Lock()
		cur := a.state.ActiveAgent
		a.state.mu.Unlock()
		a.state.AppendMessage(RoleSystem, fmt.Sprintf("Current target agent: `@%s`. Usage: `/switch <agent>` or `/switch auto`.", cur))
		return
	}
	if clean == "auto" || clean == "manager" || clean == "reset" || clean == "default" {
		a.state.mu.Lock()
		a.state.ActiveAgent = "manager"
		a.state.mu.Unlock()
		if a.gw != nil {
			_ = a.gw.SetActiveAgent(a.sessionID, "")
		}
		a.syncAssignedModel()
		a.state.AppendMessage(RoleSystem, "Switched target to `@manager` (automatic planner mode).")
		a.state.AppendLog("SYS", "Switched active agent to @manager", false)
		return
	}

	if a.gw != nil {
		catalog, err := a.gw.GetAgentCatalog()
		if err != nil {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to load catalog: %v", err))
			return
		}
		ag, ok := catalog.Agents[clean]
		if !ok {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Unknown agent `%s`. Type `/agents` to inspect available agents.", clean))
			return
		}
		if !ag.Enabled {
			_ = a.gw.SetAgentStatus(clean, true)
		}
		if err := a.gw.SetActiveAgent(a.sessionID, clean); err != nil {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to switch agent: %v", err))
			return
		}
	}

	a.state.mu.Lock()
	a.state.ActiveAgent = clean
	a.state.mu.Unlock()
	a.syncAssignedModel()
	msg := fmt.Sprintf("Switched active agent targeting to `@%s`", clean)
	a.state.AppendMessage(RoleSystem, msg)
	a.state.AppendLog("SYS", msg, false)
}

func (a *TUIAdapter) handleAgentToggle(agentID string, enable bool) {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	clean := strings.TrimPrefix(strings.TrimSpace(agentID), "@")
	if err := a.gw.SetAgentStatus(clean, enable); err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to update `@%s`: %v", clean, err))
		return
	}
	status := "enabled"
	if !enable {
		status = "disabled"
	}
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Agent `@%s` is now **%s**.", clean, status))
}

func (a *TUIAdapter) handleAgentSetModel(argStr string) {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	fields := strings.Fields(argStr)
	if len(fields) < 2 {
		a.state.AppendMessage(RoleSystem, "Usage: `/agent model <agent_id> <model_name>`")
		return
	}
	agentID := strings.TrimPrefix(fields[0], "@")
	modelName := fields[1]
	if err := a.gw.UpdateAgentModel(agentID, modelName); err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to update model: %v", err))
		return
	}
	a.syncAssignedModel()
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Updated model for `@%s` to `%s`.", agentID, modelName))
	a.state.AppendLog("SYS", fmt.Sprintf("Model for @%s -> %s", agentID, modelName), false)
}

func (a *TUIAdapter) handleModelsListCommand(ctx context.Context) {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	a.state.AppendLog("SYS", "Fetching Google GenAI model catalog...", false)
	go func() {
		models, err := a.gw.ListAvailableModels(ctx, false)
		if err != nil {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to fetch models: %v", err))
			a.triggerRedraw()
			return
		}
		var b strings.Builder
		b.WriteString(fmt.Sprintf("**Available Models (%d):**\n", len(models)))
		for _, m := range models {
			b.WriteString(fmt.Sprintf("- `%s` (%s)\n", m.Name, m.DisplayName))
		}
		a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
		a.triggerRedraw()
	}()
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
	a.state.StatusMessage = "Connecting..."
	activeAgent := a.state.ActiveAgent
	a.state.mu.Unlock()

	turnCtx, cancel := context.WithCancel(ctx)
	a.turnMu.Lock()
	if a.cancelActive != nil {
		a.cancelActive()
	}
	a.cancelActive = cancel
	a.turnMu.Unlock()

	rawReq := gateway.InboundTurnRequest{
		SessionID: a.sessionID,
		Channel:   gateway.ClientTypeCLI,
		Trigger:   gateway.TriggerInteractive,
		Prompt:    prompt,
	}
	if activeAgent != "" && activeAgent != "manager" && activeAgent != "auto" {
		rawReq.TargetAgent = activeAgent
	}

	eventCh, _, err := a.gw.SubmitTurn(turnCtx, rawReq)
	if err != nil {
		cancel()
		a.turnMu.Lock()
		a.cancelActive = nil
		a.turnMu.Unlock()
		a.state.mu.Lock()
		a.state.IsGenerating = false
		a.state.StatusMessage = ""
		a.state.mu.Unlock()

		msg := err.Error()
		if a.gw.IsQuotaExceeded(msg) {
			msg += "\n\nTip: run `/models` and `/agent model manager google:gemini-2.5-flash` to switch models."
		}
		a.state.AppendMessage(RoleError, msg)
		a.state.AppendLog("ERROR", err.Error(), true)
		return
	}

	go func() {
		defer func() {
			cancel()
			a.turnMu.Lock()
			a.cancelActive = nil
			a.turnMu.Unlock()
		}()
		a.consumeTurnStream(turnCtx, eventCh, prompt)
	}()
}

func (a *TUIAdapter) consumeTurnStream(ctx context.Context, eventCh <-chan gateway.OutboundEvent, userPrompt string) {
	var collector gateway.ResponseTextCollector
	var hadTurnErr bool

	for {
		select {
		case <-ctx.Done():
			a.state.mu.Lock()
			a.state.IsGenerating = false
			a.state.PendingHITL = nil
			a.state.StatusMessage = ""
			a.state.mu.Unlock()
			a.triggerRedraw()
			return
		case ev, ok := <-eventCh:
			if !ok {
				a.state.mu.Lock()
				a.state.IsGenerating = false
				a.state.PendingHITL = nil
				a.state.StatusMessage = ""
				a.state.mu.Unlock()
				a.triggerRedraw()

				if !hadTurnErr && a.IsVoiceEnabled() && a.gw != nil {
					if finalText := collector.Text(); finalText != "" {
						go func(origPrompt, text string) {
							meta, speakErr := a.gw.SpeakText(context.Background(), text, gateway.SpeechPlayOptions{
								Summarize:  true,
								UserPrompt: origPrompt,
								Channel:    "tui",
							})
							if speakErr != nil {
								a.state.AppendLog("VOICE-ERR", speakErr.Error(), true)
							} else {
								a.state.AppendLog("VOICE", fmt.Sprintf("Spoke via %s (%s, %.1fs)", meta.Engine, meta.Voice, meta.DurationSeconds), false)
							}
							a.triggerRedraw()
						}(userPrompt, finalText)
					}
				}
				return
			}
			if ev.Type == gateway.EventTurnError {
				hadTurnErr = true
			}
			collector.Process(ev)
			a.demuxer.Process(ev)
			a.triggerRedraw()
		}
	}
}

func (a *TUIAdapter) insertRune(r rune) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	idx := a.state.CursorPos
	if idx < 0 {
		idx = 0
	}
	if idx > len(a.state.InputBuffer) {
		idx = len(a.state.InputBuffer)
	}
	newBuf := make([]rune, 0, len(a.state.InputBuffer)+1)
	newBuf = append(newBuf, a.state.InputBuffer[:idx]...)
	newBuf = append(newBuf, r)
	newBuf = append(newBuf, a.state.InputBuffer[idx:]...)
	a.state.InputBuffer = newBuf
	a.state.CursorPos = idx + 1
}

func (a *TUIAdapter) handleBackspace() {
	a.state.mu.Lock()
	if a.state.CursorPos > 0 && len(a.state.InputBuffer) > 0 {
		idx := a.state.CursorPos - 1
		newBuf := make([]rune, 0, len(a.state.InputBuffer)-1)
		newBuf = append(newBuf, a.state.InputBuffer[:idx]...)
		newBuf = append(newBuf, a.state.InputBuffer[idx+1:]...)
		a.state.InputBuffer = newBuf
		a.state.CursorPos = idx
	}
	a.state.mu.Unlock()
	a.updateSuggestions()
}

func (a *TUIAdapter) deleteWordBackwards() {
	a.state.mu.Lock()
	if a.state.CursorPos == 0 {
		a.state.mu.Unlock()
		return
	}
	start := a.state.CursorPos
	for start > 0 && a.state.InputBuffer[start-1] == ' ' {
		start--
	}
	for start > 0 && a.state.InputBuffer[start-1] != ' ' {
		start--
	}
	newBuf := make([]rune, 0, len(a.state.InputBuffer)-(a.state.CursorPos-start))
	newBuf = append(newBuf, a.state.InputBuffer[:start]...)
	newBuf = append(newBuf, a.state.InputBuffer[a.state.CursorPos:]...)
	a.state.InputBuffer = newBuf
	a.state.CursorPos = start
	a.state.mu.Unlock()
	a.updateSuggestions()
}

func (a *TUIAdapter) updateSuggestions() {
	a.state.mu.Lock()
	if a.state.PendingHITL != nil && a.state.PendingHITL.RequiresSecret {
		a.state.Suggestions = nil
		a.state.IsSuggestVisible = false
		a.state.SuggestNavigated = false
		a.state.mu.Unlock()
		return
	}
	matches, prefix, wordStart := a.engine.Query(a.state.InputBuffer, a.state.CursorPos)
	a.state.Suggestions = matches
	a.state.ActivePrefix = prefix
	a.state.ActiveWordStart = wordStart
	a.state.IsSuggestVisible = len(matches) > 0
	a.state.SuggestNavigated = false
	if a.state.SelectedSuggest >= len(matches) {
		a.state.SelectedSuggest = 0
	}
	a.state.mu.Unlock()
}

func (a *TUIAdapter) acceptCurrentSuggestion() {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	if !a.state.IsSuggestVisible || len(a.state.Suggestions) == 0 {
		return
	}
	selected := a.state.Suggestions[a.state.SelectedSuggest]
	start := a.state.ActiveWordStart
	end := a.state.CursorPos

	replacement := []rune(selected.Token + " ")
	newBuf := make([]rune, 0, len(a.state.InputBuffer)+len(replacement))
	newBuf = append(newBuf, a.state.InputBuffer[:start]...)
	newBuf = append(newBuf, replacement...)
	newBuf = append(newBuf, a.state.InputBuffer[end:]...)

	a.state.InputBuffer = newBuf
	a.state.CursorPos = start + len(replacement)
	a.state.IsSuggestVisible = false
	a.state.SuggestNavigated = false
}

func (a *TUIAdapter) navigateHistory(delta int) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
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
	item := a.state.History[len(a.state.History)-1-newIdx]
	a.state.InputBuffer = []rune(item)
	a.state.CursorPos = len(a.state.InputBuffer)
}
