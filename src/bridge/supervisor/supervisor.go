package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"time"

	"assistant/src/bridge/protocol"
	"assistant/src/tools"
)

var (
	ErrSupervisorNotStarted = errors.New("supervisor is not started")
	ErrReadyHandshakeTimedOut = errors.New("timed out waiting for ready handshake from python daemon")
	ErrTurnNotFound         = errors.New("turn handle not found")
)

// ToolExecutor executes native tools on behalf of the supervisor.
type ToolExecutor interface {
	ExecuteWithContext(ctx context.Context, sessionID, turnID, callID, toolName, argsJSON string) (*tools.ToolResult, error)
}

// AutonomousEventHandler receives proactive background events from Python.
type AutonomousEventHandler func(evt *protocol.AutonomousEventPayload)

// Config holds options for the Go supervisor.
type Config struct {
	ProcessConfig          ProcessConfig
	ToolExecutor           ToolExecutor
	AutonomousEventHandler AutonomousEventHandler
	ReadyTimeout           time.Duration
	GracePeriod            time.Duration
	StderrLogger           *log.Logger
}

// Supervisor coordinates the Python resident daemon and multiplexes IPC frames.
type Supervisor struct {
	cfg         Config
	processMgr  *ProcessManager
	multiplexer *Multiplexer
	activeTurns map[string]*TurnHandle
	turnsMu     sync.RWMutex
	readyCh     chan struct{}
	readyOnce   sync.Once
	started     bool
	startedOnce bool
	startMu     sync.Mutex
}

// NewSupervisor constructs a Supervisor instance with the specified configuration.
func NewSupervisor(cfg Config) *Supervisor {
	if cfg.ReadyTimeout == 0 {
		cfg.ReadyTimeout = 10 * time.Second
	}
	if cfg.GracePeriod == 0 {
		cfg.GracePeriod = 3 * time.Second
	}
	return &Supervisor{
		cfg:         cfg,
		processMgr:  NewProcessManager(cfg.ProcessConfig),
		activeTurns: make(map[string]*TurnHandle),
		readyCh:     make(chan struct{}),
	}
}

// Start launches the daemon process, attaches streams, and awaits the ready handshake.
func (s *Supervisor) Start(ctx context.Context) error {
	s.startMu.Lock()
	defer s.startMu.Unlock()

	if s.started && s.processMgr.IsRunning() && s.multiplexer != nil && !s.multiplexer.IsClosed() {
		return nil
	}

	return s.startLocked(ctx)
}

func (s *Supervisor) startLocked(ctx context.Context) error {
	s.startedOnce = true

	// Clean up any lingering multiplexer or process
	if s.multiplexer != nil {
		s.multiplexer.Close()
		s.multiplexer = nil
	}
	if s.processMgr.IsRunning() {
		_ = s.processMgr.Stop(s.cfg.GracePeriod)
	}

	s.readyCh = make(chan struct{})
	s.readyOnce = sync.Once{}

	if err := s.processMgr.Start(ctx); err != nil {
		return fmt.Errorf("supervisor failed to start process: %w", err)
	}

	s.pipeStderr(s.processMgr.Stderr())

	mux := NewMultiplexer(s.processMgr.Stdout(), s.processMgr.Stdin())
	s.multiplexer = mux
	s.registerFrameHandlers()

	s.multiplexer.StartReadLoop(ctx, func(err error) {
		s.handleDisconnect(mux, err)
	})

	select {
	case <-s.readyCh:
		s.started = true
		return nil
	case <-time.After(s.cfg.ReadyTimeout):
		_ = s.processMgr.Stop(s.cfg.GracePeriod)
		return ErrReadyHandshakeTimedOut
	case <-ctx.Done():
		_ = s.processMgr.Stop(s.cfg.GracePeriod)
		return ctx.Err()
	}
}

// EnsureHealthy verifies that the daemon and multiplexer are operational, automatically restarting if needed.
func (s *Supervisor) EnsureHealthy(ctx context.Context) error {
	s.startMu.Lock()
	defer s.startMu.Unlock()

	if !s.startedOnce {
		return ErrSupervisorNotStarted
	}

	if s.started && s.processMgr.IsRunning() && s.multiplexer != nil && !s.multiplexer.IsClosed() {
		return nil
	}

	// Daemon or multiplexer is not healthy, auto-restart
	s.failAllActiveTurns(errors.New("restarting disconnected daemon"))
	return s.startLocked(ctx)
}

// Stop cleanly shuts down the child daemon and closes all active turn streams.
func (s *Supervisor) Stop() error {
	s.startMu.Lock()
	defer s.startMu.Unlock()

	if !s.started {
		return nil
	}

	s.failAllActiveTurns(errors.New("supervisor stopped"))

	if s.multiplexer != nil {
		s.multiplexer.Close()
	}

	err := s.processMgr.Stop(s.cfg.GracePeriod)
	s.started = false
	return err
}

// StartTurn initiates a reasoning turn in the Python cognitive daemon.
func (s *Supervisor) StartTurn(ctx context.Context, sessionID, turnID string, payload *protocol.StartTurnPayload) (*TurnHandle, error) {
	return s.StartTurnWithOptions(ctx, sessionID, turnID, payload, TurnOptions{})
}

// StartTurnWithOptions initiates a reasoning turn with per-turn execution hooks.
func (s *Supervisor) StartTurnWithOptions(
	ctx context.Context,
	sessionID, turnID string,
	payload *protocol.StartTurnPayload,
	opts TurnOptions,
) (*TurnHandle, error) {
	if err := s.EnsureHealthy(ctx); err != nil {
		return nil, err
	}

	handle := NewTurnHandleWithOptions(sessionID, turnID, ctx, opts)
	s.registerTurn(turnID, handle)

	frame, err := protocol.NewMasterFrame(sessionID, turnID, protocol.FrameTypeStartTurn, payload)
	if err != nil {
		s.removeTurn(turnID)
		return nil, fmt.Errorf("failed to create start_turn frame: %w", err)
	}

	if err := s.multiplexer.SendFrame(frame); err != nil {
		s.removeTurn(turnID)
		return nil, fmt.Errorf("failed to send start_turn frame: %w", err)
	}

	go s.watchTurnCancellation(ctx, sessionID, turnID)

	return handle, nil
}

// IsRunning reports whether the supervised daemon is running and ready.
func (s *Supervisor) IsRunning() bool {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	return s.started && s.processMgr.IsRunning() && s.multiplexer != nil && !s.multiplexer.IsClosed()
}

func (s *Supervisor) registerFrameHandlers() {
	s.multiplexer.On(protocol.FrameTypeReady, s.handleReadyFrame)
	s.multiplexer.On(protocol.FrameTypeToken, s.handleTokenFrame)
	s.multiplexer.On(protocol.FrameTypeAgentThought, s.handleThoughtFrame)
	s.multiplexer.On(protocol.FrameTypeToolCall, s.handleToolCallFrame)
	s.multiplexer.On(protocol.FrameTypeTurnComplete, s.handleTurnCompleteFrame)
	s.multiplexer.On(protocol.FrameTypeAutonomousEvent, s.handleAutonomousEventFrame)
	s.multiplexer.On(protocol.FrameTypeError, s.handleErrorFrame)
}

func (s *Supervisor) handleReadyFrame(_ *protocol.MasterFrame) {
	s.readyOnce.Do(func() {
		close(s.readyCh)
	})
}

func (s *Supervisor) handleTokenFrame(frame *protocol.MasterFrame) {
	var payload protocol.TokenPayload
	if err := frame.UnmarshalPayload(&payload); err != nil {
		return
	}
	if handle := s.getTurn(frame.TurnID); handle != nil {
		handle.PushToken(payload.Delta)
	}
}

func (s *Supervisor) handleThoughtFrame(frame *protocol.MasterFrame) {
	var payload protocol.AgentThoughtPayload
	if err := frame.UnmarshalPayload(&payload); err != nil {
		return
	}
	if handle := s.getTurn(frame.TurnID); handle != nil {
		handle.PushThought(payload.Thought)
	}
}

func (s *Supervisor) handleToolCallFrame(frame *protocol.MasterFrame) {
	var payload protocol.ToolCallPayload
	if err := frame.UnmarshalPayload(&payload); err != nil {
		return
	}

	if handle := s.getTurn(frame.TurnID); handle != nil {
		handle.PushToolCall(payload)
	}

	go s.executeToolCallConcurrently(frame.SessionID, frame.TurnID, payload)
}

func (s *Supervisor) executeToolCallConcurrently(sessionID, turnID string, call protocol.ToolCallPayload) {
	handle := s.getTurn(turnID)
	if s.cfg.ToolExecutor == nil {
		s.publishToolResult(handle, sessionID, turnID, buildToolResultPayload(call, nil, errors.New("tool executor not configured in supervisor"), 0))
		return
	}

	argsBytes, err := json.Marshal(call.Arguments)
	if err != nil {
		s.publishToolResult(handle, sessionID, turnID, buildToolResultPayload(call, nil, fmt.Errorf("invalid tool arguments: %w", err), 0))
		return
	}

	startTime := time.Now()
	res, execErr := s.executeToolWithConfirmation(handle, sessionID, turnID, call, string(argsBytes))
	duration := time.Since(startTime).Milliseconds()

	s.publishToolResult(handle, sessionID, turnID, buildToolResultPayload(call, res, execErr, duration))
}

func (s *Supervisor) executeToolWithConfirmation(
	handle *TurnHandle,
	sessionID, turnID string,
	call protocol.ToolCallPayload,
	argsJSON string,
) (*tools.ToolResult, error) {
	turnCtx := handle.Context()
	res, err := s.cfg.ToolExecutor.ExecuteWithContext(turnCtx, sessionID, turnID, call.CallID, call.ToolName, argsJSON)
	if err != nil {
		return res, err
	}

	challenge, needsConfirm := parseConfirmationChallenge(res)
	if !needsConfirm {
		return res, nil
	}
	return s.resolveConfirmationChallenge(turnCtx, handle, sessionID, turnID, call, argsJSON, challenge)
}

func (s *Supervisor) resolveConfirmationChallenge(
	ctx context.Context,
	handle *TurnHandle,
	sessionID, turnID string,
	call protocol.ToolCallPayload,
	argsJSON string,
	challenge confirmationChallenge,
) (*tools.ToolResult, error) {
	confirmHandler := handle.ConfirmationHandler()
	if confirmHandler == nil {
		return failedToolResult(call.CallID, fmt.Sprintf("confirmation required for %s (%s), but no approval handler is available", call.ToolName, challenge.Reason)), nil
	}

	decision, err := confirmHandler(ctx, ToolConfirmationRequest{
		SessionID:      sessionID,
		TurnID:         turnID,
		CallID:         call.CallID,
		ToolName:       call.ToolName,
		ArgsJSON:       argsJSON,
		Reason:         challenge.Reason,
		Command:        challenge.Command,
		Tier:           challenge.Tier,
		RequiresSecret: challenge.RequiresSecret,
	})
	if err != nil {
		return failedToolResult(call.CallID, fmt.Sprintf("approval failed for %s: %v", call.ToolName, err)), nil
	}
	if !decision.Approved {
		return failedToolResult(call.CallID, fmt.Sprintf("execution of %s denied by user: %s", call.ToolName, challenge.Reason)), nil
	}
	if challenge.RequiresSecret && decision.Secret == "" {
		return failedToolResult(call.CallID, fmt.Sprintf("sudo password is required to execute %s", call.ToolName)), nil
	}

	approvedArgs, err := injectConfirmationID(argsJSON, challenge.ConfirmationID)
	if err != nil {
		return failedToolResult(call.CallID, err.Error()), nil
	}

	execCtx := ctx
	if decision.Secret != "" {
		execCtx = tools.WithSudoSecret(ctx, decision.Secret)
	}

	res, err := s.cfg.ToolExecutor.ExecuteWithContext(execCtx, sessionID, turnID, call.CallID, call.ToolName, approvedArgs)
	if err != nil {
		return res, err
	}
	if _, stillChallenged := parseConfirmationChallenge(res); stillChallenged {
		return failedToolResult(call.CallID, fmt.Sprintf("confirmation token for %s expired or was rejected; please retry", call.ToolName)), nil
	}
	return res, nil
}

func (s *Supervisor) publishToolResult(handle *TurnHandle, sessionID, turnID string, payload protocol.ToolResultPayload) {
	if handle != nil {
		handle.PushToolResult(payload)
	}
	s.sendToolResult(sessionID, turnID, payload)
}

func buildToolResultPayload(call protocol.ToolCallPayload, res *tools.ToolResult, err error, durationMs int64) protocol.ToolResultPayload {
	payload := protocol.ToolResultPayload{
		CallID:     call.CallID,
		ToolName:   call.ToolName,
		DurationMs: durationMs,
	}
	if err != nil {
		payload.IsError = true
		payload.ExitCode = 1
		payload.Output = err.Error()
		return payload
	}
	if res == nil {
		return payload
	}
	payload.ExitCode = res.ExitCode
	payload.Output = res.Stdout
	if res.Stderr != "" && res.Stdout == "" {
		payload.Output = res.Stderr
	}
	payload.ArtifactPath = res.ArtifactPath
	payload.IsError = res.IsError
	if len(res.Attachments) > 0 {
		payload.Attachments = make([]protocol.MediaAttachment, 0, len(res.Attachments))
		for _, att := range res.Attachments {
			payload.Attachments = append(payload.Attachments, protocol.MediaAttachment{
				Path:     att.Path,
				MimeType: att.MimeType,
				Filename: att.Filename,
				URL:      att.URL,
			})
		}
	}
	return payload
}

func (s *Supervisor) sendToolResult(sessionID, turnID string, res protocol.ToolResultPayload) {
	frame, err := protocol.NewMasterFrame(sessionID, turnID, protocol.FrameTypeToolResult, res)
	if err != nil {
		return
	}
	_ = s.multiplexer.SendFrame(frame)
}

func (s *Supervisor) handleTurnCompleteFrame(frame *protocol.MasterFrame) {
	var payload protocol.TurnCompletePayload
	if err := frame.UnmarshalPayload(&payload); err != nil {
		return
	}
	if handle := s.getTurn(frame.TurnID); handle != nil {
		handle.Finish(&payload)
		s.removeTurn(frame.TurnID)
	}
}

func (s *Supervisor) handleErrorFrame(frame *protocol.MasterFrame) {
	var payload protocol.ErrorPayload
	if err := frame.UnmarshalPayload(&payload); err != nil {
		return
	}
	if handle := s.getTurn(frame.TurnID); handle != nil {
		handle.Fail(fmt.Errorf("[%s] %s", payload.Code, payload.Message))
		s.removeTurn(frame.TurnID)
	}
}

func (s *Supervisor) handleAutonomousEventFrame(frame *protocol.MasterFrame) {
	if s.cfg.AutonomousEventHandler == nil {
		return
	}
	var payload protocol.AutonomousEventPayload
	if err := frame.UnmarshalPayload(&payload); err == nil {
		s.cfg.AutonomousEventHandler(&payload)
	}
}

func (s *Supervisor) watchTurnCancellation(ctx context.Context, sessionID, turnID string) {
	<-ctx.Done()
	if handle := s.getTurn(turnID); handle != nil {
		cancelPayload := protocol.CancelTurnPayload{Reason: "context_cancelled"}
		frame, err := protocol.NewMasterFrame(sessionID, turnID, protocol.FrameTypeCancelTurn, cancelPayload)
		if err == nil {
			_ = s.multiplexer.SendFrame(frame)
		}
		handle.Fail(ctx.Err())
		s.removeTurn(turnID)
	}
}

func (s *Supervisor) handleDisconnect(mux *Multiplexer, err error) {
	s.startMu.Lock()
	if s.multiplexer != mux {
		s.startMu.Unlock()
		return
	}
	s.started = false
	s.startMu.Unlock()

	errMsg := "bridge disconnected"
	if err != nil {
		errMsg = fmt.Sprintf("bridge disconnected: %v", err)
	}
	s.failAllActiveTurns(errors.New(errMsg))
}

func (s *Supervisor) pipeStderr(r io.Reader) {
	if r == nil {
		return
	}
	go func() {
		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			line := scanner.Text()
			if s.cfg.StderrLogger != nil {
				s.cfg.StderrLogger.Println(line)
			}
		}
	}()
}

func (s *Supervisor) registerTurn(turnID string, handle *TurnHandle) {
	s.turnsMu.Lock()
	defer s.turnsMu.Unlock()
	s.activeTurns[turnID] = handle
}

func (s *Supervisor) getTurn(turnID string) *TurnHandle {
	s.turnsMu.RLock()
	defer s.turnsMu.RUnlock()
	return s.activeTurns[turnID]
}

func (s *Supervisor) removeTurn(turnID string) {
	s.turnsMu.Lock()
	defer s.turnsMu.Unlock()
	delete(s.activeTurns, turnID)
}

func (s *Supervisor) failAllActiveTurns(err error) {
	s.turnsMu.Lock()
	defer s.turnsMu.Unlock()
	for id, handle := range s.activeTurns {
		handle.Fail(err)
		delete(s.activeTurns, id)
	}
}
