package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"assistant/src/adapters/tui"
	"assistant/src/gateway"
	"assistant/src/orchestrator"
	"assistant/src/orchestrator/controller"
	"assistant/src/orchestrator/planner"
	"assistant/src/orchestrator/session"
	fsTools "assistant/src/tools/fs"
)

type stubPlanner struct {
	planJSON string
}

func (p *stubPlanner) Generate(_ context.Context, _, _ string) (string, error) {
	return p.planJSON, nil
}

type scriptedExecutor struct {
	fn func(ctx context.Context, input controller.TurnExecutionInput, ch chan<- gateway.OutboundEvent) error
}

func (e *scriptedExecutor) Execute(ctx context.Context, input controller.TurnExecutionInput, ch chan<- gateway.OutboundEvent) error {
	return e.fn(ctx, input, ch)
}

func main() {
	tmpRoot, err := os.MkdirTemp("", "assistant-sim-*")
	if err != nil {
		fatal("mkdir temp", err)
	}
	defer func() { _ = os.RemoveAll(tmpRoot) }()

	simulateSilentToolTurn(tmpRoot)
	simulateAllSubtasksFail(tmpRoot)
	simulateCancelledTurnIsolation(tmpRoot)
	simulateSymlinkListing(tmpRoot)

	fmt.Println("\nALL GO PIPELINE SIMULATIONS PASSED.")
}

func simulateSilentToolTurn(root string) {
	fmt.Println("=== [1] Simulating Silent Tool-Only Worker (0 streamed tokens) ===")
	gw, host, store, logDir, cleanup := buildSimStack(root, "sim1", "", &scriptedExecutor{
		fn: func(_ context.Context, input controller.TurnExecutionInput, ch chan<- gateway.OutboundEvent) error {
			ch <- gateway.OutboundEvent{
				SessionID: input.SessionID,
				TurnID:    input.TurnID,
				Type:      gateway.EventToolCall,
				AgentName: "system",
				ToolCall:  &gateway.ToolCallInfo{CallID: "c1", ToolName: "sys_exec"},
			}
			return nil
		},
	})
	defer cleanup()

	evCh, _, err := gw.SubmitTurn(context.Background(), gateway.InboundTurnRequest{
		SessionID:   "sim-silent",
		UserID:      "sim-user",
		Channel:     gateway.ClientTypeCLI,
		TargetAgent: "system",
		Prompt:      "organize notes",
	})
	if err != nil {
		fatal("submit silent turn", err)
	}
	drainAndPrintTUI("sim-silent", evCh)
	_ = host

	history, err := store.GetSessionHistory(context.Background(), "sim-silent", 10)
	if err != nil {
		fatal("get history", err)
	}
	fmt.Printf("DB messages count=%d | last_role=%s | last_content=%q\n", len(history), history[len(history)-1].Role, history[len(history)-1].Content)
	printLogSnippet(filepath.Join(logDir, "sim-silent.log"))
}

func simulateAllSubtasksFail(root string) {
	fmt.Println("\n=== [2] Simulating All Subtasks Failing (400 INVALID_ARGUMENT) ===")
	planJSON := `{"primary_goal":"Check mail","subtasks":[{"id":"task_1","description":"Read mail","assigned_worker":"productivity"}]}`
	gw, _, _, logDir, cleanup := buildSimStack(root, "sim2", planJSON, &scriptedExecutor{
		fn: func(_ context.Context, _ controller.TurnExecutionInput, _ chan<- gateway.OutboundEvent) error {
			return errors.New("Execution error: Gemini streaming error: 400 INVALID_ARGUMENT")
		},
	})
	defer cleanup()

	evCh, _, err := gw.SubmitTurn(context.Background(), gateway.InboundTurnRequest{
		SessionID: "sim-fail",
		UserID:    "sim-user",
		Channel:   gateway.ClientTypeCLI,
		Prompt:    "check my emails",
	})
	if err != nil {
		fatal("submit fail turn", err)
	}
	drainAndPrintTUI("sim-fail", evCh)
	printLogSnippet(filepath.Join(logDir, "sim-fail.log"))
}

func simulateCancelledTurnIsolation(root string) {
	fmt.Println("\n=== [3] Simulating Mid-Turn Cancel + Next Turn Isolation ===")
	planJSON := `{
		"primary_goal": "Audit and reply",
		"subtasks": [
			{"id": "task_1", "description": "Audit", "assigned_worker": "system", "depends_on": []},
			{"id": "task_2", "description": "Reply", "assigned_worker": "system", "depends_on": ["task_1"]}
		]
	}`

	ctx1, cancel1 := context.WithCancel(context.Background())
	var callNum int
	gw, _, store, logDir, cleanup := buildSimStack(root, "sim3", planJSON, &scriptedExecutor{
		fn: func(ctx context.Context, input controller.TurnExecutionInput, ch chan<- gateway.OutboundEvent) error {
			callNum++
			if callNum == 1 {
				ch <- gateway.OutboundEvent{
					SessionID: input.SessionID,
					TurnID:    input.TurnID,
					Type:      gateway.EventTokenChunk,
					AgentName: "system",
					TextDelta: "Turn 1 partial proposal before stall.",
				}
				return nil
			}
			if callNum == 2 {
				cancel1()
				<-ctx.Done()
				return ctx.Err()
			}
			ch <- gateway.OutboundEvent{
				SessionID: input.SessionID,
				TurnID:    input.TurnID,
				Type:      gateway.EventTokenChunk,
				AgentName: "system",
				TextDelta: "Turn 2 clean response.",
			}
			return nil
		},
	})
	defer cleanup()

	evCh1, _, err := gw.SubmitTurn(ctx1, gateway.InboundTurnRequest{
		SessionID: "sim-cancel",
		UserID:    "sim-user",
		Channel:   gateway.ClientTypeCLI,
		Prompt:    "first request",
	})
	if err != nil {
		fatal("submit cancelled turn", err)
	}
	for range evCh1 {
	}
	time.Sleep(50 * time.Millisecond)

	evCh2, _, err := gw.SubmitTurn(context.Background(), gateway.InboundTurnRequest{
		SessionID:   "sim-cancel",
		UserID:      "sim-user",
		Channel:     gateway.ClientTypeCLI,
		TargetAgent: "system",
		Prompt:      "second request",
	})
	if err != nil {
		fatal("submit second turn", err)
	}
	drainAndPrintTUI("sim-cancel", evCh2)

	history, err := store.GetSessionHistory(context.Background(), "sim-cancel", 10)
	if err != nil {
		fatal("get cancel history", err)
	}
	fmt.Printf("DB messages count=%d:\n", len(history))
	for _, m := range history {
		fmt.Printf("  - [%s] %q\n", m.Role, m.Content)
	}
	printLogSnippet(filepath.Join(logDir, "sim-cancel.log"))
}

func simulateSymlinkListing(root string) {
	fmt.Println("\n=== [4] Simulating Symlink Directory Inspection via fs_list ===")
	notesDir := filepath.Join(root, "Consolidated_Notes")
	externalDir := filepath.Join(root, "External_NOTES")
	_ = os.MkdirAll(notesDir, 0o755)
	_ = os.MkdirAll(externalDir, 0o755)
	_ = os.Symlink(externalDir, filepath.Join(notesDir, "NOTES"))
	_ = os.Symlink(filepath.Join(root, "does_not_exist"), filepath.Join(notesDir, "Broken"))

	argsBytes, _ := json.Marshal(fsTools.FsListArgs{Path: notesDir, MaxDepth: 1})
	res, err := fsTools.NewFsListTool().Execute(context.Background(), string(argsBytes))
	if err != nil {
		fatal("fs_list", err)
	}
	fmt.Println(strings.TrimSpace(res.Stdout))
}

func buildSimStack(
	root string,
	name string,
	planJSON string,
	exec controller.TurnExecutor,
) (*gateway.Gateway, *orchestrator.Host, *session.SQLiteStore, string, func()) {
	simDir := filepath.Join(root, name)
	logDir := filepath.Join(simDir, "logs")
	store, err := session.NewSQLiteStore(filepath.Join(simDir, "sessions.db"))
	if err != nil {
		fatal("sqlite store", err)
	}

	var mgr *planner.ManagerAgent
	if planJSON != "" {
		mgr = planner.NewManagerAgent(
			&stubPlanner{planJSON: planJSON},
			[]planner.WorkerCapability{
				{Name: "system", Description: "sys"},
				{Name: "productivity", Description: "prod"},
			},
			"",
		)
	}

	host, err := orchestrator.New(orchestrator.Config{
		Store:            store,
		Manager:          mgr,
		Executor:         exec,
		ArtifactsDir:     filepath.Join(simDir, "artifacts"),
		AgentsConfigPath: "missing_agents.json",
	})
	if err != nil {
		fatal("orchestrator.New", err)
	}

	gw, err := gateway.NewGateway(host)
	if err != nil {
		fatal("gateway.NewGateway", err)
	}

	fileLogger, err := gateway.NewSessionFileLogger(logDir)
	if err != nil {
		fatal("session file logger", err)
	}
	_ = gw.RegisterObserver("sim_logger", fileLogger)

	cleanup := func() {
		gw.Close()
		_ = fileLogger.Close()
		_ = store.Close()
	}
	return gw, host, store, logDir, cleanup
}

func drainAndPrintTUI(sessionID string, evCh <-chan gateway.OutboundEvent) {
	uiState := tui.NewUIState(sessionID)
	base := len(uiState.Messages)
	demuxer := tui.NewEventDemuxer(uiState)
	for ev := range evCh {
		demuxer.Process(ev)
	}
	for _, msg := range uiState.Messages[base:] {
		fmt.Printf("TUI Conversation -> [%s]: %q\n", msg.Role, msg.Content)
	}
}

func printLogSnippet(logPath string) {
	raw, err := os.ReadFile(logPath)
	if err != nil {
		fatal("read log", err)
	}
	fmt.Println("Session Log Output:")
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		fmt.Println("  " + line)
	}
}

func fatal(label string, err error) {
	fmt.Fprintf(os.Stderr, "Simulation error (%s): %v\n", label, err)
	os.Exit(1)
}
