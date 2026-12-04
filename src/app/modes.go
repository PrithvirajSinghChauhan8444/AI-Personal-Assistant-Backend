package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"assistant/src/adapters/cli"
	"assistant/src/adapters/telegram"
	"assistant/src/adapters/tui"
	"assistant/src/bootstrap"
	"assistant/src/gateway"
	"assistant/src/orchestrator/planner"

	"github.com/google/uuid"
)

// ResolveSessionID returns override if non-empty, or generates a new UUID.
func ResolveSessionID(override string) string {
	if override != "" {
		return override
	}
	return uuid.NewString()
}

// BindActiveSession propagates the active session ID across Gateway and MailWatcher.
func BindActiveSession(stack *bootstrap.Stack, sessionID string) {
	stack.Gateway.SetActiveSession(sessionID)
	if stack.MailWatcher != nil {
		stack.MailWatcher.SetSessionID(sessionID)
	}
}

// RunPlanOnly executes only the Manager Agent planner and prints the resulting DAG as JSON.
func RunPlanOnly(ctx context.Context, prompt string) error {
	if prompt == "" {
		return errors.New("--prompt is required when using --plan-only")
	}

	mgr := planner.NewManagerAgent(nil, nil, "")
	plan, err := mgr.Plan(ctx, prompt, nil)
	if err != nil {
		return fmt.Errorf("manager planning error: %w", err)
	}

	out, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize plan: %w", err)
	}
	fmt.Println(string(out))
	return nil
}

// RunSingleTurn executes one CLI prompt turn and streams output to stdout.
func RunSingleTurn(ctx context.Context, gw *gateway.Gateway, sessionID, prompt string) error {
	return RunSingleTurnWithOptions(ctx, gw, sessionID, prompt, false)
}

// RunSingleTurnWithOptions executes one CLI prompt turn and optionally speaks the final answer aloud.
func RunSingleTurnWithOptions(ctx context.Context, gw *gateway.Gateway, sessionID, prompt string, speak bool) error {
	req := gateway.InboundTurnRequest{
		SessionID: sessionID,
		Channel:   gateway.ClientTypeCLI,
		Prompt:    prompt,
	}
	if err := cli.RunSingleTurnWithOptions(ctx, gw, req, os.Stdout, speak); err != nil {
		return fmt.Errorf("turn error: %w", err)
	}
	return nil
}

// RunTelegramMode runs the Telegram Bot daemon bound to the assistant stack.
func RunTelegramMode(ctx context.Context, stack *bootstrap.Stack, cleanup func()) error {
	return telegram.RunGateway(ctx, telegram.GatewayOptions{
		Gateway:        stack.Gateway,
		Store:          stack.Store,
		DaemonProvider: bootstrap.NewDaemonProvider(stack),
		ConfigDir:      "config",
		TargetBinary:   filepath.Join("bin", "assistant"),
		SourcePackage:  "cmd/assistant/main.go",
		BannerTitle:    "Telegram Bot Service",
		Cleanup:        cleanup,
	})
}

// RunInteractiveMode starts either the dual-pane TUI or the terminal REPL with daemon controls attached.
func RunInteractiveMode(ctx context.Context, stack *bootstrap.Stack, sessionID string, useTUI bool) error {
	return RunInteractiveModeWithOptions(ctx, stack, sessionID, useTUI, false)
}

// RunInteractiveModeWithOptions starts the TUI or CLI REPL with optional auto-speak voice mode enabled.
func RunInteractiveModeWithOptions(ctx context.Context, stack *bootstrap.Stack, sessionID string, useTUI, speak bool) error {
	daemons := bootstrap.NewDaemonProvider(stack)

	var err error
	if useTUI {
		adapter := tui.NewTUIAdapter(stack.Gateway, os.Stdin, os.Stdout, sessionID)
		adapter.SetDaemonProvider(daemons)
		adapter.SetVoiceEnabled(speak)
		err = adapter.StartInteractive(ctx)
	} else {
		adapter := cli.NewCLIAdapter(stack.Gateway, os.Stdin, os.Stdout, sessionID)
		adapter.SetDaemonProvider(daemons)
		adapter.SetVoiceEnabled(speak)
		err = adapter.StartInteractive(ctx)
	}

	if err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("session ended with error: %w", err)
	}
	return nil
}
