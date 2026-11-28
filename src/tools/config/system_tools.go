package config

import (
	"context"
	"fmt"
	"strings"
	"time"

	"assistant/src/tools"
)

var validLogLevels = map[string]bool{
	"DEBUG": true,
	"INFO":  true,
	"WARN":  true,
	"ERROR": true,
}

// ConfigGetSystemTool reads current non-secret runtime settings from config/system.json.
type ConfigGetSystemTool struct {
	deps Dependencies
}

func NewConfigGetSystemTool(deps Dependencies) *ConfigGetSystemTool {
	return &ConfigGetSystemTool{deps: deps}
}

func (t *ConfigGetSystemTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "config_get_system",
		Category:           "config",
		Description:        "Reads the assistant's current runtime configuration from config/system.json.",
		ParameterSchema:    `{"type":"object","properties":{}}`,
		PromptUsageTip:     "Use before modifying system settings so you can verify current values.",
		Risk:               tools.RiskLow,
		RequiredCapability: "config",
	}
}

func (t *ConfigGetSystemTool) Execute(_ context.Context, _ string) (*tools.ToolResult, error) {
	sysPath := resolveConfigPath(t.deps.ConfigDir, "system.json")
	cfg, err := readJSONMap(sysPath)
	if err != nil {
		return toolError(fmt.Sprintf("failed to read %s: %v", sysPath, err)), nil
	}
	return toolJSON(map[string]interface{}{
		"path":   sysPath,
		"config": cfg,
	})
}

// ConfigSetSystemTool validates and updates allowlisted fields in config/system.json.
type ConfigSetSystemTool struct {
	deps Dependencies
}

func NewConfigSetSystemTool(deps Dependencies) *ConfigSetSystemTool {
	return &ConfigSetSystemTool{deps: deps}
}

func (t *ConfigSetSystemTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "config_set_system",
		Category:           "config",
		Description:        "Safely updates allowlisted runtime settings in config/system.json (timezone, log_level, max_turn_iterations, artifact_spillover_threshold_bytes, memory_similarity_threshold, enable_mail_watcher, default_model, active_model, auto_fallback_on_quota, tmux_headless).",
		ParameterSchema:    `{"type":"object","properties":{"timezone":{"type":"string","description":"IANA timezone (e.g. Asia/Kolkata, UTC)"},"log_level":{"type":"string","enum":["DEBUG","INFO","WARN","ERROR"]},"max_turn_iterations":{"type":"integer","description":"Default max iterations (>= 0, 0 = unlimited)"},"artifact_spillover_threshold_bytes":{"type":"integer","description":"Minimum 1024 bytes"},"memory_similarity_threshold":{"type":"number","description":"Between 0.0 and 1.0"},"enable_mail_watcher":{"type":"boolean"},"default_model":{"type":"string","description":"Updates models.default_model"},"active_model":{"type":"string","description":"Updates models.active_model"},"auto_fallback_on_quota":{"type":"boolean","description":"Updates models.auto_fallback_on_quota"},"tmux_headless":{"type":"boolean","description":"Updates tmux.headless"}}}`,
		PromptUsageTip:     "Always inspect current config with config_get_system first, and inform the user that system.json changes require an assistant restart to take effect.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "config",
	}
}

func (t *ConfigSetSystemTool) Execute(_ context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		Timezone                  *string  `json:"timezone"`
		LogLevel                  *string  `json:"log_level"`
		MaxTurnIterations         *int     `json:"max_turn_iterations"`
		ArtifactSpilloverBytes    *int     `json:"artifact_spillover_threshold_bytes"`
		MemorySimilarityThreshold *float64 `json:"memory_similarity_threshold"`
		EnableMailWatcher         *bool    `json:"enable_mail_watcher"`
		DefaultModel              *string  `json:"default_model"`
		ActiveModel               *string  `json:"active_model"`
		AutoFallbackOnQuota       *bool    `json:"auto_fallback_on_quota"`
		TmuxHeadless              *bool    `json:"tmux_headless"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}

	sysPath := resolveConfigPath(t.deps.ConfigDir, "system.json")
	cfg, err := readJSONMap(sysPath)
	if err != nil {
		return toolError(fmt.Sprintf("failed to read %s: %v", sysPath, err)), nil
	}

	var updated []string
	if args.Timezone != nil {
		tz := strings.TrimSpace(*args.Timezone)
		if tz == "" {
			return toolError("timezone cannot be empty"), nil
		}
		if _, err := time.LoadLocation(tz); err != nil {
			return toolError(fmt.Sprintf("invalid IANA timezone %q: %v", tz, err)), nil
		}
		cfg["timezone"] = tz
		updated = append(updated, "timezone")
	}

	if args.LogLevel != nil {
		lvl := strings.ToUpper(strings.TrimSpace(*args.LogLevel))
		if !validLogLevels[lvl] {
			return toolError("log_level must be one of DEBUG, INFO, WARN, ERROR"), nil
		}
		cfg["log_level"] = lvl
		updated = append(updated, "log_level")
	}

	if args.MaxTurnIterations != nil {
		if *args.MaxTurnIterations < 0 {
			return toolError("max_turn_iterations must be >= 0"), nil
		}
		cfg["max_turn_iterations"] = *args.MaxTurnIterations
		updated = append(updated, "max_turn_iterations")
	}

	if args.ArtifactSpilloverBytes != nil {
		if *args.ArtifactSpilloverBytes < 1024 {
			return toolError("artifact_spillover_threshold_bytes must be >= 1024"), nil
		}
		cfg["artifact_spillover_threshold_bytes"] = *args.ArtifactSpilloverBytes
		updated = append(updated, "artifact_spillover_threshold_bytes")
	}

	if args.MemorySimilarityThreshold != nil {
		if *args.MemorySimilarityThreshold < 0.0 || *args.MemorySimilarityThreshold > 1.0 {
			return toolError("memory_similarity_threshold must be between 0.0 and 1.0"), nil
		}
		cfg["memory_similarity_threshold"] = *args.MemorySimilarityThreshold
		updated = append(updated, "memory_similarity_threshold")
	}

	if args.EnableMailWatcher != nil {
		cfg["enable_mail_watcher"] = *args.EnableMailWatcher
		updated = append(updated, "enable_mail_watcher")
	}

	if args.DefaultModel != nil || args.ActiveModel != nil || args.AutoFallbackOnQuota != nil {
		modelsMap := ensureNestedMap(cfg, "models")
		if args.DefaultModel != nil {
			m := strings.TrimSpace(*args.DefaultModel)
			if m == "" {
				return toolError("default_model cannot be empty"), nil
			}
			modelsMap["default_model"] = m
			updated = append(updated, "models.default_model")
		}
		if args.ActiveModel != nil {
			m := strings.TrimSpace(*args.ActiveModel)
			if m == "" {
				return toolError("active_model cannot be empty"), nil
			}
			modelsMap["active_model"] = m
			updated = append(updated, "models.active_model")
		}
		if args.AutoFallbackOnQuota != nil {
			modelsMap["auto_fallback_on_quota"] = *args.AutoFallbackOnQuota
			updated = append(updated, "models.auto_fallback_on_quota")
		}
	}

	if args.TmuxHeadless != nil {
		tmuxMap := ensureNestedMap(cfg, "tmux")
		tmuxMap["headless"] = *args.TmuxHeadless
		updated = append(updated, "tmux.headless")
	}

	if len(updated) == 0 {
		return toolError("no supported settings fields provided to update"), nil
	}

	if err := writeJSONAtomic(sysPath, cfg); err != nil {
		return toolError(fmt.Sprintf("failed to write %s: %v", sysPath, err)), nil
	}

	return toolJSON(map[string]interface{}{
		"path":             sysPath,
		"updated_keys":     updated,
		"restart_required": true,
		"message":          "Saved to system.json. Restart the assistant process for boot-time settings to take effect.",
	})
}

func ensureNestedMap(root map[string]interface{}, key string) map[string]interface{} {
	if existing, ok := root[key].(map[string]interface{}); ok && existing != nil {
		return existing
	}
	created := make(map[string]interface{})
	root[key] = created
	return created
}
