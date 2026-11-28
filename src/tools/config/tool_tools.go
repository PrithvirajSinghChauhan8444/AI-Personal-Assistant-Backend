package config

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"assistant/src/tools"
)

// ConfigListToolsTool lists registered tools and their enabled/disabled state.
type ConfigListToolsTool struct {
	deps Dependencies
}

func NewConfigListToolsTool(deps Dependencies) *ConfigListToolsTool {
	return &ConfigListToolsTool{deps: deps}
}

func (t *ConfigListToolsTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "config_list_tools",
		Category:           "config",
		Description:        "Lists registered Layer 3 tools with their category, risk level, and enabled status.",
		ParameterSchema:    `{"type":"object","properties":{"category":{"type":"string","description":"Optional category filter (e.g. filesystem, system, browser, workspace, config)"},"status":{"type":"string","enum":["all","enabled","disabled"],"description":"Filter by enabled status","default":"all"}}}`,
		PromptUsageTip:     "Use to inspect which tools exist and whether a tool is currently enabled or disabled.",
		Risk:               tools.RiskLow,
		RequiredCapability: "config",
	}
}

func (t *ConfigListToolsTool) Execute(_ context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.deps.Tools == nil {
		return toolError("tool control plane is not attached"), nil
	}
	var args struct {
		Category string `json:"category"`
		Status   string `json:"status"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}

	catFilter := strings.ToLower(strings.TrimSpace(args.Category))
	statusFilter := strings.ToLower(strings.TrimSpace(args.Status))
	if statusFilter == "" {
		statusFilter = "all"
	}

	all := t.deps.Tools.ListToolStatuses()
	filtered := make([]tools.ToolStatusInfo, 0, len(all))
	for _, item := range all {
		if catFilter != "" && strings.ToLower(item.Category) != catFilter {
			continue
		}
		if statusFilter == "enabled" && !item.Enabled {
			continue
		}
		if statusFilter == "disabled" && item.Enabled {
			continue
		}
		filtered = append(filtered, item)
	}

	return toolJSON(map[string]interface{}{
		"count": len(filtered),
		"tools": filtered,
	})
}

// ConfigSetToolStatusTool toggles a tool online/offline and persists the toggle to config/tools.json.
type ConfigSetToolStatusTool struct {
	deps Dependencies
}

func NewConfigSetToolStatusTool(deps Dependencies) *ConfigSetToolStatusTool {
	return &ConfigSetToolStatusTool{deps: deps}
}

func (t *ConfigSetToolStatusTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "config_set_tool_status",
		Category:           "config",
		Description:        "Enables or disables a registered Layer 3 tool at runtime and persists the toggle to config/tools.json.",
		ParameterSchema:    `{"type":"object","properties":{"tool_name":{"type":"string","description":"Exact registered tool name (e.g. sys_exec, browser_navigate)"},"enabled":{"type":"boolean","description":"True to enable, false to disable"}},"required":["tool_name","enabled"]}`,
		PromptUsageTip:     "Self-configuration tools (config_*) cannot be disabled to prevent lockout.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "config",
	}
}

func (t *ConfigSetToolStatusTool) Execute(_ context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.deps.Tools == nil {
		return toolError("tool control plane is not attached"), nil
	}
	var args struct {
		ToolName string `json:"tool_name"`
		Enabled  *bool  `json:"enabled"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}
	toolName := strings.TrimSpace(args.ToolName)
	if toolName == "" {
		return toolError("tool_name cannot be empty"), nil
	}
	if args.Enabled == nil {
		return toolError("enabled boolean is required"), nil
	}
	if !*args.Enabled && strings.HasPrefix(toolName, "config_") {
		return toolError(fmt.Sprintf("cannot disable protected configuration tool %q", toolName)), nil
	}

	if err := t.deps.Tools.SetToolStatus(toolName, *args.Enabled); err != nil {
		return toolError(fmt.Sprintf("failed to set tool %q status: %v", toolName, err)), nil
	}

	toolsPath := resolveConfigPath(t.deps.ConfigDir, "tools.json")
	if err := persistToolToggle(toolsPath, toolName, *args.Enabled); err != nil {
		return toolError(fmt.Sprintf("updated runtime state for %q, but failed to persist %s: %v", toolName, toolsPath, err)), nil
	}

	return toolJSON(map[string]interface{}{
		"tool_name":    toolName,
		"enabled":      *args.Enabled,
		"persisted_to": toolsPath,
		"applied_live": true,
	})
}

func persistToolToggle(toolsPath, toolName string, enabled bool) error {
	toggles := make(map[string]bool)
	data, err := os.ReadFile(toolsPath)
	if err == nil && len(strings.TrimSpace(string(data))) > 0 {
		if unmarshalErr := json.Unmarshal(data, &toggles); unmarshalErr != nil {
			return fmt.Errorf("malformed tools.json: %w", unmarshalErr)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}

	toggles[toolName] = enabled
	return writeJSONAtomic(toolsPath, toggles)
}
