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
	"strings"
	"sync"
	"syscall"
	"time"

	"assistant/src/gateway"
	"assistant/src/skills"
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
	if initialSkills, err := skills.Discover(); err == nil {
		engine.SetSkills(initialSkills)
	}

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
