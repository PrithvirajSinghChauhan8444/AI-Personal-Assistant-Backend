package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"assistant/src/bridge/supervisor"
	"assistant/src/gateway"
	"assistant/src/gateway/watchers/gmail"
	"assistant/src/mcp"
	"assistant/src/notify"
	"assistant/src/orchestrator"
	"assistant/src/orchestrator/manifest"
	"assistant/src/orchestrator/safety"
	"assistant/src/orchestrator/session"
	"assistant/src/scheduler"
	"assistant/src/tools"
	configtools "assistant/src/tools/config"
	"assistant/src/tools/dispatcher"
	"assistant/src/tools/workspace"
)

// ModelsConfig defines default, active, and fallback LLM models.
type ModelsConfig struct {
	Provider            string   `json:"provider"`
	DefaultModel        string   `json:"default_model"`
	ActiveModel         string   `json:"active_model"`
	FallbackModels      []string `json:"fallback_models"`
	AutoFallbackOnQuota bool     `json:"auto_fallback_on_quota"`
}

// Config defines the unified runtime configuration for the assistant application.
type Config struct {
	WorkspaceDir               string       `json:"workspace_dir"`
	ArtifactsDir               string       `json:"artifacts_dir"`
	DatabasePath               string       `json:"database_path"`
	NotesDir                   string       `json:"notes_dir"`
	AllowedAccessRoots         []string     `json:"allowed_access_roots"`
	Timezone                   string       `json:"timezone"`
	LogLevel                   string       `json:"log_level"`
	MaxTurnIterations          int          `json:"max_turn_iterations"`
	ArtifactSpilloverThreshold int64        `json:"artifact_spillover_threshold_bytes"`
	ConfigDir                  string       `json:"config_dir"`
	Standalone                 bool         `json:"standalone"`
	EnableMailWatcher          bool         `json:"enable_mail_watcher"`
	EnableScheduler            bool         `json:"enable_scheduler"`
	Models                     ModelsConfig `json:"models"`
	ReadyTimeout               time.Duration
	GracePeriod                time.Duration
}

// Stack encapsulates all initialized layers of the production assistant backend.
type Stack struct {
	Config       Config
	Store        session.Store
	Gatekeeper   *safety.Gatekeeper
	ToolRegistry *tools.ToolRegistry
	Supervisor   *supervisor.Supervisor
	TurnExecutor orchestrator.TurnExecutor
	Orchestrator *orchestrator.Orchestrator
	Gateway      *gateway.Gateway
	MailWatcher  *gmail.WatcherManager
	Notifier     notify.Notifier
	Scheduler    *scheduler.SchedulerDaemon
	MCPHub       *mcp.Hub
}

// DefaultConfig returns production default configurations.
func DefaultConfig() Config {
	return Config{
		WorkspaceDir:       "workspace",
		ArtifactsDir:       filepath.Join("workspace", "artifacts"),
		DatabasePath:       filepath.Join("workspace", "data", "sessions.db"),
		NotesDir:           filepath.Join("workspace", "obsidian_vault"),
		AllowedAccessRoots: []string{"workspace"},
		Timezone:           "UTC",
		LogLevel:           "INFO",
		MaxTurnIterations:  0,
		ConfigDir:          "config",
		EnableMailWatcher:  true,
		EnableScheduler:    true,
		Models: ModelsConfig{
			Provider:     "google",
			DefaultModel: "google:gemini-3.5-flash-lite",
			ActiveModel:  "google:gemini-3.5-flash-lite",
			FallbackModels: []string{
				"google:gemini-3.5-flash-lite",
				"google:gemini-2.5-flash",
				"google:gemini-2.5-pro",
				"google:gemini-2.5-flash-lite",
				"google:gemini-1.5-flash",
			},
			AutoFallbackOnQuota: true,
		},
		ReadyTimeout:       15 * time.Second,
		GracePeriod:        3 * time.Second,
	}
}

// LoadConfig reads the system.json configuration file or falls back to defaults.
func LoadConfig(path string) Config {
	cfg := DefaultConfig()
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	return cfg
}

// BuildStack initializes the full end-to-end production architecture:
// Layer 1 (Gateway) -> Layer 2 (Orchestrator + SQLite Store + Gatekeeper) ->
// Layer 3 (Tool Engine + Native Registry) -> Layer 4 (IPC Bridge Supervisor) -> Layer 6 (Cognitive Agents).
func BuildStack(ctx context.Context, cfg Config) (*Stack, func(), error) {
	if cfg.ConfigDir == "" {
		cfg.ConfigDir = "config"
	}
	if cfg.ReadyTimeout == 0 {
		cfg.ReadyTimeout = 15 * time.Second
	}
	if cfg.GracePeriod == 0 {
		cfg.GracePeriod = 3 * time.Second
	}

	// 1. Ensure runtime directories exist
	_ = os.MkdirAll(cfg.WorkspaceDir, 0755)
	_ = os.MkdirAll(cfg.ArtifactsDir, 0755)
	_ = os.MkdirAll(filepath.Dir(cfg.DatabasePath), 0755)

	// 2. Initialize Layer 2 Persistent SQLite Store
	store, err := session.NewSQLiteStore(cfg.DatabasePath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to initialize session store at %s: %w", cfg.DatabasePath, err)
	}

	// 3. Initialize Layer 2 Safety Gatekeeper
	agentsConfigPath := filepath.Join(cfg.ConfigDir, "agents.json")
	_ = manifest.SyncControlRegistry(agentsConfigPath, "src/agents")
	gk := safety.NewGatekeeper()
	_ = gk.LoadPoliciesFromManifests(agentsConfigPath, "src/agents")
	safetyConfigPath := filepath.Join(cfg.ConfigDir, "safety_policies.json")
	if _, err := os.Stat(safetyConfigPath); err == nil {
		_ = gk.LoadPoliciesFromFile(safetyConfigPath)
	}

	// 4. Initialize Tool Engine (Layer 3) and IPC Bridge Supervisor (Layer 4)
	var turnExecutor orchestrator.TurnExecutor
	var bridgeSup *supervisor.Supervisor
	var toolRegistry *tools.ToolRegistry
	var mcpHub *mcp.Hub
	var mcpMu sync.Mutex
	mcpDone := make(chan struct{})

	if !cfg.Standalone {
		spillThreshold := cfg.ArtifactSpilloverThreshold
		if spillThreshold <= 0 {
			spillThreshold = tools.DefaultSpilloverThresholdBytes
		}
		toolSpillover := tools.NewSpilloverManager(cfg.ArtifactsDir, int(spillThreshold))
		toolRegistry = tools.NewToolRegistry(store.DB(), toolSpillover)

		if err := dispatcher.RegisterAllTools(toolRegistry, cfg.ConfigDir); err != nil {
			// Non-fatal warning logged to stderr
			_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to register some native tools: %v\n", err)
		}

		// Load user-defined tool toggles from config/tools.json if present
		toolsConfigPath := filepath.Join(cfg.ConfigDir, "tools.json")
		if err := toolRegistry.LoadConfigFile(toolsConfigPath); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to load %s: %v\n", toolsConfigPath, err)
		}

		// Initialize MCP Hub asynchronously so external MCP servers (npx/python) do not block CLI/TUI boot.
		go func() {
			defer close(mcpDone)
			hub, mcpErr := dispatcher.RegisterMCPTools(ctx, toolRegistry, cfg.ConfigDir)
			if mcpErr != nil {
				_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to initialize MCP hub tools: %v\n", mcpErr)
			}
			if hub != nil {
				mcpMu.Lock()
				mcpHub = hub
				mcpMu.Unlock()
				_ = toolRegistry.LoadConfigFile(toolsConfigPath)
			}
		}()

		bridgeCfg := supervisor.Config{
			ProcessConfig: supervisor.ProcessConfig{
				PythonBinary: "",
				ModulePath:   "src.bridge.daemon",
			},
			ToolExecutor: toolRegistry,
			ReadyTimeout: cfg.ReadyTimeout,
			GracePeriod:  cfg.GracePeriod,
		}

		bridgeSup = supervisor.NewSupervisor(bridgeCfg)
		if err := bridgeSup.Start(ctx); err != nil {
			store.Close()
			return nil, nil, fmt.Errorf("failed to start Layer 4 Python resident daemon: %w", err)
		}

		turnExecutor = orchestrator.NewBridgeTurnExecutor(bridgeSup)
	} else {
		close(mcpDone)
		turnExecutor = orchestrator.NewStandaloneExecutor()
	}

	// 5. Initialize Layer 2 Orchestrator
	orch, err := orchestrator.New(orchestrator.Config{
		Store:            store,
		Gatekeeper:       gk,
		Executor:         turnExecutor,
		ArtifactsDir:     cfg.ArtifactsDir,
		AgentsConfigPath: agentsConfigPath,
	})
	if err != nil {
		if bridgeSup != nil {
			_ = bridgeSup.Stop()
		}
		store.Close()
		return nil, nil, fmt.Errorf("failed to initialize orchestrator: %w", err)
	}

	// 6. Initialize Layer 1 Gateway backed by Orchestrator
	gw, err := gateway.NewGateway(orch)
	if err != nil {
		if bridgeSup != nil {
			_ = bridgeSup.Stop()
		}
		store.Close()
		return nil, nil, fmt.Errorf("failed to initialize gateway: %w", err)
	}

	// 6.5 Initialize OS Notifier and Scheduler Daemon
	desktopNotifier := notify.NewDesktopNotifier(
		notify.WithSpeakFunc(newAudioSpeakFunc(cfg.ConfigDir)),
	)

	var schedDaemon *scheduler.SchedulerDaemon
	schedStore, schedErr := scheduler.NewSQLiteStore(store.DB())
	if schedErr != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to initialize scheduler store: %v\n", schedErr)
	} else {
		gwAdapter := newSchedulerGatewayAdapter(gw)
		schedDaemon, schedErr = scheduler.NewSchedulerDaemon(scheduler.DaemonConfig{
			Store:           schedStore,
			Notifier:        desktopNotifier,
			Dispatcher:      gwAdapter,
			Publisher:       gwAdapter,
			DefaultTimezone: cfg.Timezone,
		})
		if schedErr != nil {
			_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to initialize scheduler daemon: %v\n", schedErr)
		} else if cfg.EnableScheduler {
			if err := schedDaemon.Start(ctx); err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to start scheduler daemon: %v\n", err)
			}
		}
	}

	// 6.6 Register self-configuration, notification, and scheduler tools bound to live control planes
	if toolRegistry != nil {
		adapter := newConfigControlAdapter(gw, orch)
		if err := dispatcher.RegisterConfigTools(toolRegistry, configtools.Dependencies{
			ConfigDir: cfg.ConfigDir,
			Agents:    adapter,
			Tools:     toolRegistry,
			Router:    adapter,
		}); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to register config tools: %v\n", err)
		}
		if err := dispatcher.RegisterNotifyTools(toolRegistry, desktopNotifier); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to register notify tools: %v\n", err)
		}
		if schedDaemon != nil {
			if err := dispatcher.RegisterSchedulerTools(toolRegistry, schedDaemon); err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to register scheduler tools: %v\n", err)
			}
		}
		toolsConfigPath := filepath.Join(cfg.ConfigDir, "tools.json")
		_ = toolRegistry.LoadConfigFile(toolsConfigPath)
	}

	// 7. Initialize proactive Gmail Watcher if enabled
	var mailWatcher *gmail.WatcherManager
	if cfg.EnableMailWatcher {
		googleClient := workspace.NewGoogleClient(cfg.ConfigDir)
		mailWatcher = gmail.NewWatcherManager(gmail.ManagerConfig{
			ConfigDir:    cfg.ConfigDir,
			Gateway:      gw,
			GoogleClient: googleClient,
			WatcherCfg:   gmail.DefaultWatcherConfig(),
		})
		if err := mailWatcher.Start(ctx); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to start mail watcher: %v\n", err)
		}
	}

	mcpMu.Lock()
	hubSnapshot := mcpHub
	mcpMu.Unlock()

	stack := &Stack{
		Config:       cfg,
		Store:        store,
		Gatekeeper:   gk,
		ToolRegistry: toolRegistry,
		Supervisor:   bridgeSup,
		TurnExecutor: turnExecutor,
		Orchestrator: orch,
		Gateway:      gw,
		MailWatcher:  mailWatcher,
		Notifier:     desktopNotifier,
		Scheduler:    schedDaemon,
		MCPHub:       hubSnapshot,
	}

	cleanup := func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			if schedDaemon != nil {
				_ = schedDaemon.Stop()
			}
			if mailWatcher != nil {
				_ = mailWatcher.Stop()
			}
			if gw != nil {
				gw.Close()
			}
			if bridgeSup != nil {
				_ = bridgeSup.Stop()
			}
			select {
			case <-mcpDone:
			case <-time.After(500 * time.Millisecond):
			}
			mcpMu.Lock()
			hub := mcpHub
			mcpMu.Unlock()
			if hub != nil {
				hub.Close()
			}
			store.Close()
		}()

		select {
		case <-done:
		case <-time.After(2 * time.Second):
			// Timeout safeguard: force-kill python bridge subprocess if still running
			if bridgeSup != nil {
				_ = bridgeSup.Stop()
			}
		}
	}

	return stack, cleanup, nil
}
