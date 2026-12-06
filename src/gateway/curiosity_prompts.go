package gateway

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var curiosityScopeKeys = map[string]string{
	"":             "default",
	"full":         "default",
	"all":          "default",
	"deep":         "default",
	"dirs":         "dirs",
	"dir":          "dirs",
	"directories":  "dirs",
	"folders":      "dirs",
	"apps":         "apps",
	"software":     "apps",
	"bindings":     "bindings",
	"binds":        "bindings",
	"keybinds":     "bindings",
	"shortcuts":    "bindings",
	"interview":    "interview",
	"profile":      "interview",
	"personality":  "interview",
	"expectations": "interview",
	"questions":    "questions",
	"ask":          "questions",
	"curious":      "questions",
	"learn":        "questions",
	"devices":      "devices",
	"device":       "devices",
	"tech":         "tech",
	"preferences":  "tech",
	"stacks":       "tech",
}

// CuriosityPrompt loads the audit prompt for a given /curiosity scope from config/prompts/curiosity_prompts.json.
func CuriosityPrompt(scope string) string {
	prompts := loadCuriosityPrompts()
	clean := strings.ToLower(strings.TrimSpace(scope))
	if key, ok := curiosityScopeKeys[clean]; ok {
		if prompt, exists := prompts[key]; exists && prompt != "" {
			return prompt
		}
	}
	if tmpl, ok := prompts["fallback_template"]; ok && tmpl != "" {
		return fmt.Sprintf(tmpl, scope)
	}
	if clean == "" {
		return "Run Curiosity & System Audit Mode: perform a full read-only audit of my system and save findings to the Memory Vault."
	}
	return fmt.Sprintf("Run Curiosity & System Audit Mode focused on: %s. Save verified findings to the Memory Vault.", scope)
}

func loadCuriosityPrompts() map[string]string {
	raw, err := os.ReadFile(filepath.Join("config", "prompts", "curiosity_prompts.json"))
	if err != nil {
		return map[string]string{}
	}
	parsed := make(map[string]string)
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return map[string]string{}
	}
	return parsed
}
