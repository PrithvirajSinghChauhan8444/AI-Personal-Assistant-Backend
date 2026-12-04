package app

import (
	"flag"
	"path/filepath"

	"assistant/src/bootstrap"
)

// Options holds CLI flags for the primary assistant entrypoint.
type Options struct {
	Prompt    string
	PlanOnly  bool
	SessionID string
	Telegram  bool
	TUI       bool
	LiveLogs  bool
	Speak     bool
}

// ParseOptions reads config/system.json, parses CLI flags, and returns runtime options and config.
func ParseOptions() (Options, bootstrap.Config) {
	sysCfg := bootstrap.LoadConfig(filepath.Join("config", "system.json"))

	prompt := flag.String("prompt", "", "Single prompt execution mode")
	planOnly := flag.Bool("plan-only", false, "Run only the Manager Agent planner and print the task plan DAG without dispatching workers")
	standalone := flag.Bool("standalone", false, "Run in standalone mode without Layer 4 Python bridge")
	sessionID := flag.String("session", "", "Session ID override")
	workspaceDir := flag.String("workspace", sysCfg.WorkspaceDir, "Path to agent workspace directory")
	dbPath := flag.String("db", sysCfg.DatabasePath, "Path to SQLite session database")
	artifactsDir := flag.String("artifacts", sysCfg.ArtifactsDir, "Path to artifacts directory")
	watchMail := flag.Bool("watch-mail", true, "Enable proactive background Gmail watcher daemon")
	runTelegram := flag.Bool("telegram", false, "Run Telegram Bot ingress gateway daemon")
	runTUI := flag.Bool("tui", false, "Run full interactive dual-pane TUI adapter")
	liveLogs := flag.Bool("live-logs", false, "Stream live operational logs directly to the server terminal")
	speak := flag.Bool("speak", false, "Auto-speak final assistant responses using local neural TTS (Kokoro/Piper)")
	flag.Parse()

	sysCfg.WorkspaceDir = *workspaceDir
	sysCfg.DatabasePath = *dbPath
	sysCfg.ArtifactsDir = *artifactsDir
	sysCfg.Standalone = *standalone
	sysCfg.EnableMailWatcher = *prompt == "" && *watchMail

	opts := Options{
		Prompt:    *prompt,
		PlanOnly:  *planOnly,
		SessionID: *sessionID,
		Telegram:  *runTelegram,
		TUI:       *runTUI,
		LiveLogs:  *liveLogs,
		Speak:     *speak,
	}
	return opts, sysCfg
}
