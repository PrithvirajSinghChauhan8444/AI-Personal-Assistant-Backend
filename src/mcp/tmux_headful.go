package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

type systemTmuxConfig struct {
	Tmux struct {
		Headless *bool `json:"headless"`
	} `json:"tmux"`
}

var preferredTerminals = []string{
	"kitty",
	"alacritty",
	"foot",
	"wezterm",
	"ghostty",
	"gnome-terminal",
	"konsole",
	"xfce4-terminal",
	"xterm",
}

// isTmuxHeadfulEnabled reads config/system.json and returns true unless tmux.headless is explicitly true.
func isTmuxHeadfulEnabled() bool {
	candidates := []string{
		filepath.Join("config", "system.json"),
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "config", "system.json"))
	}

	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var cfg systemTmuxConfig
		if err := json.Unmarshal(data, &cfg); err == nil && cfg.Tmux.Headless != nil {
			return !*cfg.Tmux.Headless
		}
	}
	return true
}

func resolveSessionNameAndAttached(target string) (string, bool, bool) {
	cmd := exec.Command("tmux", "display-message", "-p", "-t", target, "#{session_name}\t#{session_attached}")
	out, err := cmd.Output()
	if err != nil {
		return "", false, false
	}
	parts := strings.Split(strings.TrimSpace(string(out)), "\t")
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		return "", false, false
	}
	sessionName := strings.TrimSpace(parts[0])
	attached := len(parts) > 1 && strings.TrimSpace(parts[1]) == "1"
	return sessionName, attached, true
}

func findTerminalEmulator() string {
	if envTerm := strings.TrimSpace(os.Getenv("TERMINAL")); envTerm != "" {
		if path, err := exec.LookPath(envTerm); err == nil {
			return path
		}
	}
	for _, candidate := range preferredTerminals {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	return ""
}

func buildTerminalAttachCommand(termPath, sessionName string) *exec.Cmd {
	base := filepath.Base(termPath)
	var cmd *exec.Cmd
	if base == "gnome-terminal" {
		cmd = exec.Command(termPath, "--", "tmux", "attach-session", "-t", sessionName)
	} else {
		cmd = exec.Command(termPath, "-e", "tmux", "attach-session", "-t", sessionName)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

func attachHeadfulTerminal(sessionName string) string {
	termPath := findTerminalEmulator()
	if termPath == "" {
		return fmt.Sprintf("[tmux] Headful mode enabled, but no GUI terminal emulator was found in PATH for session '%s'.", sessionName)
	}

	cmd := buildTerminalAttachCommand(termPath, sessionName)
	if err := cmd.Start(); err != nil {
		return fmt.Sprintf("[tmux] Headful attach failed (%s) for session '%s': %v", filepath.Base(termPath), sessionName, err)
	}
	return fmt.Sprintf("[tmux] Opened headful terminal (%s) attached to session '%s'.", filepath.Base(termPath), sessionName)
}

// ensureTmuxHeadful attaches a visible GUI terminal window to a newly created tmux session when headful mode is enabled.
func ensureTmuxHeadful(args map[string]any) string {
	if !isTmuxHeadfulEnabled() {
		return ""
	}
	rawName, _ := args["name"].(string)
	sessionName := strings.TrimSpace(rawName)
	if sessionName == "" {
		return ""
	}
	if resolved, attached, ok := resolveSessionNameAndAttached(sessionName); ok {
		if attached {
			return ""
		}
		sessionName = resolved
	}
	return attachHeadfulTerminal(sessionName)
}

// ensureTmuxHeadfulForExecute re-attaches a visible GUI terminal if an existing session became detached (e.g., user closed its window).
func ensureTmuxHeadfulForExecute(args map[string]any) string {
	if !isTmuxHeadfulEnabled() {
		return ""
	}
	rawPane, _ := args["paneId"].(string)
	paneID := strings.TrimSpace(rawPane)
	if paneID == "" {
		return ""
	}
	sessionName, attached, ok := resolveSessionNameAndAttached(paneID)
	if !ok || attached {
		return ""
	}
	return attachHeadfulTerminal(sessionName)
}

var interactiveCommandPrefixes = []string{
	"ssh ", "ssh\t", "sftp ", "scp ", "sudo ", "su ", "passwd",
	"python", "ipython", "node", "psql", "mysql", "sqlite3",
	"vim", "nvim", "nano", "less ", "man ", "htop", "btop", "top",
	"watch ", "docker exec", "kubectl exec", "telnet ", "ftp ",
}

var shellNames = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true,
}

func isInteractiveTmuxCommand(command string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(command))
	if trimmed == "ssh" || trimmed == "sudo" || trimmed == "su" || trimmed == "python" || trimmed == "python3" || trimmed == "node" {
		return true
	}
	for _, pfx := range interactiveCommandPrefixes {
		if strings.HasPrefix(trimmed, pfx) {
			return true
		}
	}
	return false
}

func isPaneRunningInteractiveProcess(paneID string) bool {
	if strings.TrimSpace(paneID) == "" {
		return false
	}
	cmd := exec.Command("tmux", "display-message", "-p", "-t", paneID, "#{pane_current_command}")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	proc := strings.TrimSpace(strings.ToLower(string(out)))
	if proc == "" {
		return false
	}
	return !shellNames[proc]
}

// prepareTmuxExecuteArgs forces rawMode=true for interactive commands or panes already running an interactive process,
// preventing TMUX_MCP_START/TMUX_MCP_DONE wrapper markers from corrupting SSH, sudo, REPLs, or password prompts.
func prepareTmuxExecuteArgs(args map[string]any) {
	if args == nil {
		return
	}
	if raw, ok := args["rawMode"].(bool); ok && raw {
		return
	}
	cmdStr, _ := args["command"].(string)
	paneID, _ := args["paneId"].(string)
	if isInteractiveTmuxCommand(cmdStr) || isPaneRunningInteractiveProcess(paneID) {
		args["rawMode"] = true
	}
}
