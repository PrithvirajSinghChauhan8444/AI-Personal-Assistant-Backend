package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"assistant/src/gateway"
	"github.com/google/uuid"
)

// DaemonStatus represents the operational status of a background service.
type DaemonStatus struct {
	Name   string
	State  string // "RUNNING", "WATCHING", "SYNCED", "STOPPED", "DISABLED", "IDLE"
	Detail string
	Active bool
}

// DaemonProvider exposes lifecycle operations and health inspection for background daemons.
type DaemonProvider interface {
	ListDaemons() []DaemonStatus
	RestartDaemon(ctx context.Context, name string) error
	StopDaemon(ctx context.Context, name string) error
	StartDaemon(ctx context.Context, name string) error
}

// CLIAdapter manages clean interactive terminal sessions and one-off turn runs.
type CLIAdapter struct {
	gw             *gateway.Gateway
	sessionID      string
	in             io.Reader
	out            io.Writer
	daemonProvider DaemonProvider
	voiceEnabled   bool
}

// NewCLIAdapter creates an adapter targeting the specified I/O streams.
func NewCLIAdapter(gw *gateway.Gateway, in io.Reader, out io.Writer, sessionID string) *CLIAdapter {
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	if sessionID == "" {
		sessionID = uuid.NewString()
	}
	return &CLIAdapter{
		gw:        gw,
		sessionID: sessionID,
		in:        in,
		out:       out,
	}
}

// SetDaemonProvider attaches a daemon supervisor provider to the CLI adapter.
func (a *CLIAdapter) SetDaemonProvider(dp DaemonProvider) {
	a.daemonProvider = dp
}

// SetVoiceEnabled toggles automatic local TTS playback of final turn responses.
func (a *CLIAdapter) SetVoiceEnabled(enabled bool) {
	a.voiceEnabled = enabled
}

// StartInteractive launches the clean interactive terminal REPL session.
func (a *CLIAdapter) StartInteractive(ctx context.Context) error {
	repl := NewTerminalREPL(a.gw, a.in, a.out, a.sessionID)
	repl.SetDaemonProvider(a.daemonProvider)
	repl.SetVoiceEnabled(a.voiceEnabled)
	return repl.Run(ctx)
}

// RunSingleTurn executes a single turn request to completion and streams output.
func RunSingleTurn(ctx context.Context, gw *gateway.Gateway, rawReq gateway.InboundTurnRequest, out io.Writer) error {
	return RunSingleTurnWithOptions(ctx, gw, rawReq, out, false)
}

// RunSingleTurnWithOptions executes a single turn request and optionally speaks the final response aloud.
func RunSingleTurnWithOptions(ctx context.Context, gw *gateway.Gateway, rawReq gateway.InboundTurnRequest, out io.Writer, speak bool) error {
	fmt.Fprint(out, RenderStatus("CLI", "Turn initiated. Connecting to control plane..."))

	eventCh, _, err := gw.SubmitTurn(ctx, rawReq)
	if err != nil {
		return fmt.Errorf("single turn submission failed: %w", err)
	}

	streamRenderer := NewStreamRenderer(out)
	defer streamRenderer.Flush()

	var collector gateway.ResponseTextCollector
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	lastActivity := time.Now()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			elapsed := time.Since(lastActivity).Truncate(time.Second)
			if elapsed >= 2*time.Second {
				streamRenderer.RenderHeartbeat(elapsed)
			}
		case ev, ok := <-eventCh:
			if !ok {
				streamRenderer.Flush()
				if speak && gw != nil {
					if finalText := collector.Text(); finalText != "" {
						if _, speakErr := gw.SpeakText(ctx, finalText, gateway.SpeechPlayOptions{
							Summarize:  true,
							UserPrompt: rawReq.Prompt,
							Channel:    "cli",
						}); speakErr != nil {
							fmt.Fprint(out, RenderError(fmt.Sprintf("TTS playback failed: %v", speakErr)))
						}
					}
				}
				return nil
			}
			lastActivity = time.Now()
			collector.Process(ev)
			streamRenderer.RenderEvent(ev)
		}
	}
}

func renderSingleEvent(out io.Writer, ev gateway.OutboundEvent) {
	renderer := NewStreamRenderer(out)
	renderer.RenderEvent(ev)
	renderer.Flush()
}
