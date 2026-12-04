package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"assistant/src/adapters/telegram"
	"assistant/src/bootstrap"
	"assistant/src/orchestrator/manifest"
)

func main() {
	sysCfg := parseTelegramStackConfig()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, sysCfg); err != nil {
		fmt.Fprintf(os.Stderr, "Fatal: %v\n", err)
		os.Exit(1)
	}
}

type telegramRuntimeConfig struct {
	sysCfg   bootstrap.Config
	liveLogs bool
}

func parseTelegramStackConfig() telegramRuntimeConfig {
	sysCfg := bootstrap.LoadConfig(filepath.Join("config", "system.json"))

	workspaceDir := flag.String("workspace", sysCfg.WorkspaceDir, "Path to agent workspace directory")
	dbPath := flag.String("db", sysCfg.DatabasePath, "Path to SQLite session database")
	artifactsDir := flag.String("artifacts", sysCfg.ArtifactsDir, "Path to artifacts directory")
	standalone := flag.Bool("standalone", false, "Run in standalone mode without Layer 4 Python bridge")
	watchMail := flag.Bool("watch-mail", true, "Enable proactive background Gmail watcher daemon")
	liveLogs := flag.Bool("live-logs", false, "Stream live operational logs directly to the server terminal")
	flag.Parse()

	sysCfg.WorkspaceDir = *workspaceDir
	sysCfg.DatabasePath = *dbPath
	sysCfg.ArtifactsDir = *artifactsDir
	sysCfg.Standalone = *standalone
	sysCfg.EnableMailWatcher = *watchMail

	return telegramRuntimeConfig{
		sysCfg:   sysCfg,
		liveLogs: *liveLogs,
	}
}

func run(ctx context.Context, cfg telegramRuntimeConfig) error {
	_ = manifest.SyncControlRegistry(filepath.Join("config", "agents.json"), "src/agents")

	stack, stackCleanup, err := bootstrap.BuildStack(ctx, cfg.sysCfg)
	if err != nil {
		return fmt.Errorf("failed to initialize system stack: %w", err)
	}

	sessionLogsDir := filepath.Join("workspace", "logs", "sessions")
	closeLogs := bootstrap.AttachSessionLoggers(stack.Gateway, sessionLogsDir, cfg.liveLogs, os.Stdout)

	fullCleanup := func() {
		closeLogs()
		stackCleanup()
	}
	defer fullCleanup()

	return telegram.RunGateway(ctx, telegram.GatewayOptions{
		Gateway:        stack.Gateway,
		Store:          stack.Store,
		DaemonProvider: bootstrap.NewDaemonProvider(stack),
		ConfigDir:      "config",
		TargetBinary:   filepath.Join("bin", "telegram"),
		SourcePackage:  "cmd/telegram/main.go",
		BannerTitle:    "Telegram Remote Gateway",
		Cleanup:        fullCleanup,
	})
}
