package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"assistant/src/tools"
)

type personaSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Active      bool   `json:"active"`
}

// ConfigListPersonasTool lists available persona markdown files from config/personas/.
type ConfigListPersonasTool struct {
	deps Dependencies
}

func NewConfigListPersonasTool(deps Dependencies) *ConfigListPersonasTool {
	return &ConfigListPersonasTool{deps: deps}
}

func (t *ConfigListPersonasTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "config_list_personas",
		Category:           "config",
		Description:        "Lists all available assistant personas from config/personas/ and shows which persona is active.",
		ParameterSchema:    `{"type":"object","properties":{}}`,
		PromptUsageTip:     "Use to discover valid persona IDs and check which persona is currently active.",
		Risk:               tools.RiskLow,
		RequiredCapability: "config",
	}
}

func (t *ConfigListPersonasTool) Execute(_ context.Context, _ string) (*tools.ToolResult, error) {
	personasDir := resolveConfigPath(t.deps.ConfigDir, "personas")
	sysPath := resolveConfigPath(t.deps.ConfigDir, "system.json")

	items, activeID, err := scanPersonasDir(personasDir, sysPath)
	if err != nil {
		return toolError(err.Error()), nil
	}

	return toolJSON(map[string]interface{}{
		"active_persona": activeID,
		"personas_dir":   personasDir,
		"personas":       items,
	})
}

// ConfigSetPersonaTool switches the active assistant persona live mid-chat in config/system.json.
type ConfigSetPersonaTool struct {
	deps Dependencies
}

func NewConfigSetPersonaTool(deps Dependencies) *ConfigSetPersonaTool {
	return &ConfigSetPersonaTool{deps: deps}
}

func (t *ConfigSetPersonaTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "config_set_persona",
		Category:           "config",
		Description:        "Switches the active assistant persona mid-chat (persisted to config/system.json; applies immediately on the next turn without restarting).",
		ParameterSchema:    `{"type":"object","properties":{"persona_id":{"type":"string","description":"Persona identifier matching a file in config/personas/ (e.g. current, buddy, companion)"}},"required":["persona_id"]}`,
		PromptUsageTip:     "Use config_list_personas first if unsure of available persona IDs. Applies immediately on the next turn without restart.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "config",
	}
}

func (t *ConfigSetPersonaTool) Execute(_ context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		PersonaID string `json:"persona_id"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}

	cleanID := strings.ToLower(strings.TrimSpace(args.PersonaID))
	if cleanID == "" {
		return toolError("persona_id is required"), nil
	}

	personasDir := resolveConfigPath(t.deps.ConfigDir, "personas")
	sysPath := resolveConfigPath(t.deps.ConfigDir, "system.json")

	items, _, err := scanPersonasDir(personasDir, sysPath)
	if err != nil {
		return toolError(err.Error()), nil
	}

	var matched *personaSummary
	var validIDs []string
	for i := range items {
		validIDs = append(validIDs, items[i].ID)
		if items[i].ID == cleanID {
			items[i].Active = true
			matched = &items[i]
		}
	}
	if matched == nil {
		return toolError(fmt.Sprintf("unknown persona %q (available: %s)", cleanID, strings.Join(validIDs, ", "))), nil
	}

	cfg, err := readJSONMap(sysPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return toolError(fmt.Sprintf("failed to read %s: %v", sysPath, err)), nil
		}
		cfg = make(map[string]interface{})
	}
	cfg["persona"] = cleanID

	if err := writeJSONAtomic(sysPath, cfg); err != nil {
		return toolError(fmt.Sprintf("failed to write %s: %v", sysPath, err)), nil
	}

	return toolJSON(map[string]interface{}{
		"active_persona":   cleanID,
		"persona":          matched,
		"restart_required": false,
		"message":          fmt.Sprintf("Persona switched to %q. Applies immediately on the next turn.", cleanID),
	})
}

func scanPersonasDir(personasDir, sysPath string) ([]personaSummary, string, error) {
	entries, err := os.ReadDir(personasDir)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read personas directory %q: %w", personasDir, err)
	}

	activeID := "buddy"
	if cfg, cfgErr := readJSONMap(sysPath); cfgErr == nil {
		if raw, ok := cfg["persona"].(string); ok && strings.TrimSpace(raw) != "" {
			activeID = strings.ToLower(strings.TrimSpace(raw))
		}
	}

	var out []personaSummary
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		id := strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		if id == "" {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(personasDir, e.Name()))
		if readErr != nil {
			continue
		}
		name, desc := parsePersonaHeader(string(raw), id)
		out = append(out, personaSummary{
			ID:          id,
			Name:        name,
			Description: desc,
			Active:      id == activeID,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})

	return out, activeID, nil
}

func parsePersonaHeader(raw, id string) (name, description string) {
	defaultName := strings.ToUpper(id[:1]) + id[1:]
	name = defaultName
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "# ") && name == defaultName {
			if candidate := strings.TrimSpace(strings.TrimPrefix(trimmed, "# ")); candidate != "" {
				name = candidate
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "description:") {
			description = strings.TrimSpace(trimmed[len("description:"):])
			break
		}
		break
	}
	return name, description
}
