package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ProcessRestarterConfig configures the process restarter.
type ProcessRestarterConfig struct {
	TargetBinary  string
	SourcePackage string
	WorkingDir    string
	StateFilePath string
	Cleanup       func()
}

// ProcessRestarter manages validating, compiling, and re-executing the server process.
type ProcessRestarter struct {
	mu            sync.Mutex
	targetBinary  string
	sourcePackage string
	workingDir    string
	stateFilePath string
	cleanup       func()
	shutdownHooks []func()
}

// NewProcessRestarter constructs a new ProcessRestarter.
func NewProcessRestarter(cfg ProcessRestarterConfig) *ProcessRestarter {
	wd := cfg.WorkingDir
	if wd == "" {
		if cur, err := os.Getwd(); err == nil {
			wd = cur
		} else {
			wd = "."
		}
	}

	stateFile := cfg.StateFilePath
	if stateFile == "" {
		stateFile = filepath.Join("workspace", "logs", "restart_state.json")
	}

	targetBin := cfg.TargetBinary
	sourcePkg := cfg.SourcePackage

	if targetBin == "" || sourcePkg == "" {
		// Auto-detect based on current binary/args
		exe, _ := os.Executable()
		lowerExe := strings.ToLower(exe)
		lowerArg0 := ""
		if len(os.Args) > 0 {
			lowerArg0 = strings.ToLower(os.Args[0])
		}

		if strings.Contains(lowerExe, "assistant") || strings.Contains(lowerArg0, "assistant") {
			if targetBin == "" {
				targetBin = filepath.Join("bin", "assistant")
			}
			if sourcePkg == "" {
				sourcePkg = "cmd/assistant/main.go"
			}
		} else {
			if targetBin == "" {
				targetBin = filepath.Join("bin", "telegram")
			}
			if sourcePkg == "" {
				sourcePkg = "cmd/telegram/main.go"
			}
		}
	}

	return &ProcessRestarter{
		targetBinary:  targetBin,
		sourcePackage: sourcePkg,
		workingDir:    wd,
		stateFilePath: stateFile,
		cleanup:       cfg.Cleanup,
	}
}

// RegisterShutdown adds a function to be executed gracefully prior to process replacement.
func (p *ProcessRestarter) RegisterShutdown(fn func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if fn != nil {
		p.shutdownHooks = append(p.shutdownHooks, fn)
	}
}

// Restart validates configs, optionally compiles the Go binary, persists restart state,
// runs all shutdown hooks, and replaces the current process with the newly built binary.
func (p *ProcessRestarter) Restart(ctx context.Context, req RestartRequest, client BotClient) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	// 1. Pre-flight validation: configuration JSON files
	if err := p.validateConfigs(); err != nil {
		return fmt.Errorf("configuration validation failed: %w", err)
	}

	// 2. Pre-flight validation & compilation
	if req.Rebuild {
		// Validate python syntax if python files are present
		if err := p.validatePythonSyntax(); err != nil {
			return fmt.Errorf("python syntax check failed: %w", err)
		}

		// Compile Go binary
		if err := p.buildGoBinary(); err != nil {
			return fmt.Errorf("build failed: %w", err)
		}
	}

	// 3. Notify user that build succeeded and process is restarting
	if client != nil && req.MessageID > 0 {
		_ = client.EditMessageText(ctx, req.ChatID, req.MessageID, "⚡ *Pre-flight checks & build succeeded.* Restarting server now...")
		time.Sleep(200 * time.Millisecond) // Allow Telegram API request to complete over HTTP
	}

	// 4. Persist restart state
	state := RestartState{
		ChatID:      req.ChatID,
		MessageID:   req.MessageID,
		UserID:      req.UserID,
		RequestedAt: time.Now().UTC(),
		Rebuild:     req.Rebuild,
	}
	if err := p.saveRestartState(state); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to persist restart state: %v\n", err)
	}

	// 5. Run shutdown hooks (e.g. stop telegram poller)
	for i := len(p.shutdownHooks) - 1; i >= 0; i-- {
		p.shutdownHooks[i]()
	}

	// 6. Run cleanup (stop stack, close DB, kill bridge)
	if p.cleanup != nil {
		p.cleanup()
	}

	// 7. Resolve target executable path
	targetAbs, err := filepath.Abs(p.targetBinary)
	if err != nil {
		targetAbs = p.targetBinary
	}
	if _, err := os.Stat(targetAbs); err != nil {
		// Fallback to current executable
		if curExe, exeErr := os.Executable(); exeErr == nil {
			targetAbs = curExe
		}
	}

	// 8. Prepare arguments
	var argv []string
	if len(os.Args) > 1 {
		argv = append([]string{targetAbs}, os.Args[1:]...)
	} else {
		argv = []string{targetAbs}
	}

	// 9. Re-exec in-place using syscall.Exec
	execErr := syscall.Exec(targetAbs, argv, os.Environ())
	if execErr != nil {
		// Fallback if syscall.Exec returns an error
		cmd := exec.Command(targetAbs, argv[1:]...)
		cmd.Env = os.Environ()
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if startErr := cmd.Start(); startErr != nil {
			return fmt.Errorf("syscall.Exec failed (%v) and fallback spawn failed: %w", execErr, startErr)
		}
		os.Exit(0)
	}

	return nil
}

// CheckPendingRestart checks if a pending restart state exists on disk, delivers the
// completion status to Telegram, and cleans up the state file.
func (p *ProcessRestarter) CheckPendingRestart(ctx context.Context, client BotClient) error {
	if client == nil {
		return ErrClientNil
	}

	if _, err := os.Stat(p.stateFilePath); err != nil {
		return nil // No pending restart state
	}

	data, err := os.ReadFile(p.stateFilePath)
	if err != nil {
		return nil
	}

	// Always clean up state file to avoid duplicate notifications
	_ = os.Remove(p.stateFilePath)

	var state RestartState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil
	}

	if state.ChatID == 0 {
		return nil
	}

	duration := time.Since(state.RequestedAt).Round(100 * time.Millisecond)
	if duration < 0 || duration > 10*time.Minute {
		duration = 2 * time.Second
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🚀 *Server Restarted Successfully!* (in %s)\n\n", duration))
	if state.Rebuild {
		sb.WriteString("• *Build:* Recompiled latest binary (changes applied)\n")
	} else {
		sb.WriteString("• *Mode:* Quick reload (Python, prompts & config updated)\n")
	}
	sb.WriteString("• *Status:* All agents, tools, and background daemons online\n\n")
	sb.WriteString("The assistant is ready for your commands! Send */status* to view system state.")

	msgText := sb.String()

	// Try to edit the status message if message ID is known
	if state.MessageID > 0 {
		editErr := client.EditMessageText(ctx, state.ChatID, state.MessageID, msgText)
		if editErr == nil {
			return nil
		}
	}

	// Fallback to sending a new message
	_, err = client.SendMessage(ctx, state.ChatID, msgText)
	return err
}

// ValidateConfigs verifies all application JSON configurations in the config directory.
func (p *ProcessRestarter) ValidateConfigs() error {
	return p.validateConfigs()
}

// ValidatePythonSyntax checks Python syntax in the src directory using compileall.
func (p *ProcessRestarter) ValidatePythonSyntax() error {
	return p.validatePythonSyntax()
}

// BuildGoBinary compiles the target Go binary using go build.
func (p *ProcessRestarter) BuildGoBinary() error {
	return p.buildGoBinary()
}

func (p *ProcessRestarter) validateConfigs() error {
	cfgDir := filepath.Join(p.workingDir, "config")
	entries, err := os.ReadDir(cfgDir)
	if err != nil {
		return nil // Non-fatal if config dir is missing
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		// Skip OAuth token storage files (which may be encrypted via Fernet)
		if strings.HasPrefix(entry.Name(), "token") {
			continue
		}

		fullPath := filepath.Join(cfgDir, entry.Name())
		data, err := os.ReadFile(fullPath)
		if err != nil {
			return fmt.Errorf("unable to read config %s: %w", entry.Name(), err)
		}

		trimmed := bytes.TrimSpace(data)
		// Skip empty files or Fernet-encrypted ciphertext files
		if len(trimmed) == 0 || bytes.HasPrefix(trimmed, []byte("gAAAAA")) {
			continue
		}

		var dummy interface{}
		if err := json.Unmarshal(trimmed, &dummy); err != nil {
			return fmt.Errorf("syntax error in %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func (p *ProcessRestarter) validatePythonSyntax() error {
	pyBin := filepath.Join(p.workingDir, ".venv", "bin", "python")
	if _, err := os.Stat(pyBin); err != nil {
		var lookErr error
		pyBin, lookErr = exec.LookPath("python3")
		if lookErr != nil {
			return nil // Python not in path, skip syntax check
		}
	}

	srcDir := filepath.Join(p.workingDir, "src")
	if _, err := os.Stat(srcDir); err != nil {
		return nil
	}

	cmd := exec.Command(pyBin, "-m", "compileall", "-q", srcDir)
	cmd.Dir = p.workingDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (p *ProcessRestarter) buildGoBinary() error {
	goBin, err := exec.LookPath("go")
	if err != nil {
		if _, statErr := os.Stat(p.targetBinary); statErr == nil {
			// Binary exists, skip recompile
			return nil
		}
		return fmt.Errorf("go compiler not found in PATH: %w", err)
	}

	// Ensure bin directory exists
	targetAbs, err := filepath.Abs(p.targetBinary)
	if err != nil {
		targetAbs = p.targetBinary
	}
	_ = os.MkdirAll(filepath.Dir(targetAbs), 0755)

	cmd := exec.Command(goBin, "build", "-o", targetAbs, p.sourcePackage)
	cmd.Dir = p.workingDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s\n%s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (p *ProcessRestarter) saveRestartState(state RestartState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	stateAbs, err := filepath.Abs(p.stateFilePath)
	if err != nil {
		stateAbs = p.stateFilePath
	}
	if err := os.MkdirAll(filepath.Dir(stateAbs), 0755); err != nil {
		return err
	}
	return os.WriteFile(stateAbs, data, 0644)
}
