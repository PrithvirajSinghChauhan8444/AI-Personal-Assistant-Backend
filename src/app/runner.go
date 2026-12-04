package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"assistant/src/bootstrap"
	"assistant/src/orchestrator/manifest"
)

// Run executes the primary assistant lifecycle for the selected CLI mode.
func Run(ctx context.Context, opts Options, sysCfg bootstrap.Config) error {
	_ = manifest.SyncControlRegistry(filepath.Join("config", "agents.json"), "src/agents")

	if opts.PlanOnly {
		return RunPlanOnly(ctx, opts.Prompt)
	}

	stack, stackCleanup, err := bootstrap.BuildStack(ctx, sysCfg)
	if err != nil {
		return fmt.Errorf("failed to initialize system stack: %w", err)
	}

	activeSession := ResolveSessionID(opts.SessionID)
	BindActiveSession(stack, activeSession)

	sessionLogsDir := filepath.Join("workspace", "logs", "sessions")
	closeLogs := bootstrap.AttachSessionLoggers(stack.Gateway, sessionLogsDir, opts.LiveLogs && !opts.TUI, os.Stdout)

	fullCleanup := func() {
		closeLogs()
		stackCleanup()
	}
	defer fullCleanup()

	switch {
	case opts.Prompt != "":
		return RunSingleTurnWithOptions(ctx, stack.Gateway, activeSession, opts.Prompt, opts.Speak)
	case opts.Telegram:
		return RunTelegramMode(ctx, stack, fullCleanup)
	default:
		return RunInteractiveModeWithOptions(ctx, stack, activeSession, opts.TUI, opts.Speak)
	}
}
