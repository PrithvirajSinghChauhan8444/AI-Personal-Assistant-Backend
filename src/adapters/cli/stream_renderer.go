package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"assistant/src/adapters/markdown"
	"assistant/src/gateway"
	"golang.org/x/term"
)

// StreamRenderer coordinates real-time token streaming with structured harness logs.
// It ensures that status updates, tool invocations, and agent thoughts never corrupt
// or interleave awkwardly with live streaming Markdown token text.
type StreamRenderer struct {
	out                io.Writer
	isTTY              bool
	termWidth          int
	md                 *markdown.StreamProcessor
	livePreviewRows    int
	livePreviewPrinted bool
	inTokenStream      bool
	tokenEndsNewline   bool
	inThoughtStream    bool
	thoughtEndsNewline bool
	lastActivity       time.Time
	mu                 sync.Mutex
}

// NewStreamRenderer creates an initialized StreamRenderer.
func NewStreamRenderer(out io.Writer) *StreamRenderer {
	isTTY := false
	wrapWidth := 0
	if f, ok := out.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		isTTY = true
		if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 20 {
			wrapWidth = w - 2
		}
	}
	return &StreamRenderer{
		out:                out,
		isTTY:              isTTY,
		termWidth:          wrapWidth,
		md:                 markdown.NewStreamProcessor(markdown.Options{Width: wrapWidth}),
		tokenEndsNewline:   true,
		thoughtEndsNewline: true,
		lastActivity:       time.Now(),
	}
}

// SetWidth configures the target wrapping width for Markdown rendering.
func (r *StreamRenderer) SetWidth(width int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.termWidth = width
	if r.md != nil {
		r.md.SetWidth(width)
	}
}

// RenderEvent dispatches and renders an OutboundEvent based on its event category.
func (r *StreamRenderer) RenderEvent(ev gateway.OutboundEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastActivity = time.Now()

	switch ev.Type {
	case gateway.EventTokenChunk:
		r.renderTokenChunk(ev)
	case gateway.EventThoughtChunk:
		r.renderThoughtChunk(ev)
	case gateway.EventThoughtComplete:
		r.renderThoughtComplete(ev)
	case gateway.EventStatusUpdate:
		r.renderStatusUpdate(ev)
	case gateway.EventPhaseChange:
		r.renderPhaseChange(ev)
	case gateway.EventPlanCreated:
		r.renderPlanCreated(ev)
	case gateway.EventPlanDiagnostic:
		r.renderPlanDiagnostic(ev)
	case gateway.EventSubtaskStart:
		r.renderSubtaskStart(ev)
	case gateway.EventSubtaskProgress:
		r.renderSubtaskProgress(ev)
	case gateway.EventSubtaskComplete:
		r.renderSubtaskComplete(ev)
	case gateway.EventSubtaskFailed:
		r.renderSubtaskFailed(ev)
	case gateway.EventToolCall:
		r.renderToolCall(ev)
	case gateway.EventToolResult:
		r.renderToolResult(ev)
	case gateway.EventSystemLog:
		r.renderSystemLog(ev)
	case gateway.EventHITLRequest:
		r.renderHITLRequest(ev)
	case gateway.EventTurnComplete:
		r.renderTurnComplete(ev)
	case gateway.EventTurnError:
		r.renderTurnError(ev)
	default:
		r.ensureCleanLine()
		fmt.Fprintf(r.out, "[%s] %s\n", ev.Type, ev.StatusMsg)
	}
}

// RenderHeartbeat renders a progress heartbeat only if token streaming is inactive.
func (r *StreamRenderer) RenderHeartbeat(elapsed time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Never interrupt active token streaming or thought streaming with heartbeats
	if r.inTokenStream || r.inThoughtStream {
		return
	}

	fmt.Fprint(r.out, RenderHeartbeat(elapsed))
}

// Flush ensures any trailing line or buffered Markdown block is cleanly rendered and terminated.
func (r *StreamRenderer) Flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ensureCleanLine()
}

func (r *StreamRenderer) ensureCleanLine() {
	if r.inTokenStream {
		r.clearLivePreview()
		if r.md != nil {
			if rem := r.md.Flush(); rem != "" {
				fmt.Fprint(r.out, rem)
				r.tokenEndsNewline = strings.HasSuffix(rem, "\n")
			}
			r.md.Reset()
		}
		if !r.tokenEndsNewline {
			fmt.Fprintln(r.out)
			r.tokenEndsNewline = true
		}
		r.inTokenStream = false
	}
	if r.inThoughtStream {
		if !r.thoughtEndsNewline {
			fmt.Fprintln(r.out)
			r.thoughtEndsNewline = true
		}
		r.inThoughtStream = false
	}
}

func (r *StreamRenderer) clearLivePreview() {
	if !r.isTTY || !r.livePreviewPrinted {
		return
	}
	if r.livePreviewRows > 0 {
		fmt.Fprintf(r.out, "\033[%dA\r\033[J", r.livePreviewRows)
	} else {
		fmt.Fprint(r.out, "\r\033[J")
	}
	r.livePreviewRows = 0
	r.livePreviewPrinted = false
}

func (r *StreamRenderer) refreshTTYWidth() {
	if !r.isTTY {
		return
	}
	if f, ok := r.out.(*os.File); ok {
		if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 20 {
			r.termWidth = w - 2
			if r.md != nil {
				r.md.SetWidth(r.termWidth)
			}
		}
	}
}

func (r *StreamRenderer) renderTokenChunk(ev gateway.OutboundEvent) {
	if ev.TextDelta == "" {
		return
	}
	if r.inThoughtStream {
		if !r.thoughtEndsNewline {
			fmt.Fprintln(r.out)
			r.thoughtEndsNewline = true
		}
		r.inThoughtStream = false
	}

	if !r.inTokenStream {
		r.inTokenStream = true
		r.refreshTTYWidth()
		// Add a blank line separator if transitioning from logs to markdown tokens
		if r.tokenEndsNewline {
			fmt.Fprintln(r.out)
		}
	}

	if r.md == nil {
		fmt.Fprint(r.out, ev.TextDelta)
		r.tokenEndsNewline = strings.HasSuffix(ev.TextDelta, "\n")
		return
	}

	if r.isTTY {
		r.clearLivePreview()
		finalized := r.md.Write(ev.TextDelta)
		if finalized != "" {
			fmt.Fprint(r.out, finalized)
			r.tokenEndsNewline = strings.HasSuffix(finalized, "\n")
		}
		if preview := r.md.Preview(); preview != "" {
			fmt.Fprint(r.out, preview)
			r.livePreviewRows = strings.Count(preview, "\n")
			r.livePreviewPrinted = true
			r.tokenEndsNewline = false
		}
		return
	}

	finalized := r.md.Write(ev.TextDelta)
	if finalized != "" {
		fmt.Fprint(r.out, finalized)
		r.tokenEndsNewline = strings.HasSuffix(finalized, "\n")
	} else if r.md.HasPending() {
		r.tokenEndsNewline = false
	}
}

func (r *StreamRenderer) renderThoughtChunk(ev gateway.OutboundEvent) {
	if ev.TextDelta == "" {
		return
	}

	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderThought(ev.AgentName, ev.TextDelta))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderStatusUpdate(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderStatus(ev.AgentName, ev.StatusMsg))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderToolCall(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	argsJSON := ""
	toolName := ""
	callID := ""
	if ev.ToolCall != nil {
		argsJSON = ev.ToolCall.ArgsJSON
		toolName = ev.ToolCall.ToolName
		callID = ev.ToolCall.CallID
	}
	fmt.Fprint(r.out, RenderToolCall(ev.AgentName, toolName, argsJSON, callID))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderToolResult(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	if ev.ToolResult != nil {
		fmt.Fprint(r.out, RenderToolResult(
			ev.AgentName,
			ev.ToolResult.ToolName,
			ev.ToolResult.ExitCode,
			ev.ToolResult.Output,
			ev.ToolResult.ArtifactPath,
			ev.ToolResult.DurationMs,
			ev.ToolResult.IsError,
		))
	} else {
		fmt.Fprint(r.out, RenderToolResult(
			ev.AgentName,
			"",
			0,
			ev.StatusMsg,
			"",
			0,
			false,
		))
	}
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderHITLRequest(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderHITLPrompt(ev.HITL))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderTurnComplete(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderTurnMetrics(ev.Metrics))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderTurnError(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderError(ev.Error))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderPhaseChange(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderPhaseChange(ev.Phase, ev.AgentName, ev.StatusMsg))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderPlanCreated(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderPlanCreated(ev.Plan))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderPlanDiagnostic(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderPlanDiagnostic(ev.Diagnostic))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderSubtaskStart(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderSubtaskStart(ev.Subtask))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderSubtaskProgress(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	if ev.StatusMsg != "" {
		fmt.Fprint(r.out, RenderStatus(ev.AgentName, ev.StatusMsg))
	}
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderSubtaskComplete(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderSubtaskComplete(ev.Subtask))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderSubtaskFailed(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderSubtaskFailed(ev.Subtask))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderThoughtComplete(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderThoughtComplete(ev.AgentName, ev.StatusMsg))
	r.tokenEndsNewline = true
}

func (r *StreamRenderer) renderSystemLog(ev gateway.OutboundEvent) {
	r.ensureCleanLine()
	fmt.Fprint(r.out, RenderSystemLog(ev.Log))
	r.tokenEndsNewline = true
}
