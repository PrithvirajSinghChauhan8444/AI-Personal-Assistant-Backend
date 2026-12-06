package skills

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type configFile struct {
	SearchPaths []string `json:"search_paths"`
	Disabled    []string `json:"disabled"`
	Enabled     []string `json:"enabled"`
}

type systemConfig struct {
	WorkspaceDir string `json:"workspace_dir"`
}

func (r *Registry) readConfig() (configFile, error) {
	cfg := configFile{
		SearchPaths: []string{"{workspace_dir}/skills", "skills", "~/.claude/skills", "~/.agents/skills"},
	}
	raw, err := os.ReadFile(r.configPath)
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("read skills config %s: %w", r.configPath, err)
	}
	var parsed configFile
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return cfg, fmt.Errorf("parse skills config %s: %w", r.configPath, err)
	}
	if len(parsed.SearchPaths) > 0 {
		cfg.SearchPaths = parsed.SearchPaths
	}
	cfg.Disabled = parsed.Disabled
	cfg.Enabled = parsed.Enabled
	return cfg, nil
}

func (r *Registry) resolveWorkspaceDir() string {
	raw, err := os.ReadFile(r.systemConfigPath)
	if err == nil {
		var sysCfg systemConfig
		if json.Unmarshal(raw, &sysCfg) == nil && strings.TrimSpace(sysCfg.WorkspaceDir) != "" {
			return expandTilde(strings.TrimSpace(sysCfg.WorkspaceDir))
		}
	}
	if abs, err := filepath.Abs("workspace"); err == nil {
		return abs
	}
	return "workspace"
}

func resolveSearchPath(rawPath, workspaceDir string) string {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "{workspace_dir}", workspaceDir)
	p = expandTilde(p)
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func expandTilde(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}
