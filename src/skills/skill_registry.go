// Package skills provides cross-platform SKILL.md discovery and command parsing
// for all client adapters (TUI, CLI, Telegram, Web).
package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill holds lightweight SKILL.md metadata for discovery and autocomplete.
type Skill struct {
	Name        string
	Description string
	Source      string
}

// CommandAction identifies a parsed /skill or /skills user action.
type CommandAction string

const (
	ActionList  CommandAction = "list"
	ActionClear CommandAction = "clear"
	ActionUse   CommandAction = "use"
)

// Command represents a parsed skill slash-command from any adapter.
type Command struct {
	Action    CommandAction
	SkillName string
	Prompt    string
}

// Registry discovers and queries SKILL.md skills from configured directories.
type Registry struct {
	configPath       string
	systemConfigPath string
}

// NewRegistry returns a Registry using the standard config/skills.json and config/system.json paths.
func NewRegistry() *Registry {
	return &Registry{
		configPath:       filepath.Join("config", "skills.json"),
		systemConfigPath: filepath.Join("config", "system.json"),
	}
}

// NewRegistryWithPaths returns a Registry targeting explicit config file paths.
func NewRegistryWithPaths(configPath, systemConfigPath string) *Registry {
	return &Registry{
		configPath:       configPath,
		systemConfigPath: systemConfigPath,
	}
}

// Discover loads skills using the default Registry.
func Discover() ([]Skill, error) {
	return NewRegistry().Load()
}

// Load scans configured search paths and returns enabled skills sorted by name.
func (r *Registry) Load() ([]Skill, error) {
	cfg, err := r.readConfig()
	if err != nil {
		return nil, err
	}
	wsDir := r.resolveWorkspaceDir()
	filter := buildSkillFilter(cfg.Disabled, cfg.Enabled)

	seen := make(map[string]bool)
	var result []Skill
	for _, rawRoot := range cfg.SearchPaths {
		root := resolveSearchPath(rawRoot, wsDir)
		if root == "" {
			continue
		}
		found, err := scanSkillRoot(root, classifySource(root, wsDir), filter, seen)
		if err != nil {
			return nil, err
		}
		result = append(result, found...)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

// Find returns the named skill (case-insensitive) if present.
func Find(list []Skill, name string) (Skill, bool) {
	target := strings.ToLower(strings.TrimSpace(name))
	for _, s := range list {
		if s.Name == target {
			return s, true
		}
	}
	return Skill{}, false
}

// FormatDirective wraps a user prompt with an explicit skill-load instruction.
func FormatDirective(skillName, userPrompt string) string {
	clean := strings.ToLower(strings.TrimSpace(skillName))
	return fmt.Sprintf(
		"[Skill Selected: %s]\nLoad and follow the `%s` skill (via `skill_load(name=%q)`) for the following request:\n\n%s",
		clean,
		clean,
		clean,
		strings.TrimSpace(userPrompt),
	)
}

// ParseCommand parses /skills, /skill clear, /skill:<name> [prompt], and /skill <name> [prompt].
func ParseCommand(input string) (Command, bool) {
	trimmed := strings.TrimSpace(input)
	lower := strings.ToLower(trimmed)
	switch {
	case lower == "/skills" || lower == "/skill" || lower == "/skill list":
		return Command{Action: ActionList}, true
	case lower == "/skill clear" || lower == "/skill off" || lower == "/skill none":
		return Command{Action: ActionClear}, true
	case strings.HasPrefix(lower, "/skill:"):
		return parseUseCommand(trimmed[len("/skill:"):]), true
	case strings.HasPrefix(lower, "/skill "):
		return parseUseCommand(trimmed[len("/skill "):]), true
	default:
		return Command{}, false
	}
}

func parseUseCommand(rest string) Command {
	clean := strings.TrimSpace(rest)
	if clean == "" {
		return Command{Action: ActionList}
	}
	if idx := strings.IndexAny(clean, " \t\n"); idx >= 0 {
		return Command{
			Action:    ActionUse,
			SkillName: strings.ToLower(strings.TrimSpace(clean[:idx])),
			Prompt:    strings.TrimSpace(clean[idx+1:]),
		}
	}
	return Command{
		Action:    ActionUse,
		SkillName: strings.ToLower(clean),
	}
}

type skillFilter struct {
	disabled map[string]bool
	enabled  map[string]bool
}

func buildSkillFilter(disabled, enabled []string) skillFilter {
	f := skillFilter{disabled: toLowerSet(disabled)}
	if enabled != nil {
		f.enabled = toLowerSet(enabled)
	}
	return f
}

func (f skillFilter) allows(name string) bool {
	if name == "" || f.disabled[name] {
		return false
	}
	if f.enabled != nil && !f.enabled[name] {
		return false
	}
	return true
}

func toLowerSet(items []string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, item := range items {
		if clean := strings.ToLower(strings.TrimSpace(item)); clean != "" {
			set[clean] = true
		}
	}
	return set
}

func classifySource(root, workspaceDir string) string {
	wsSkills, _ := filepath.Abs(filepath.Join(workspaceDir, "skills"))
	localSkills, _ := filepath.Abs("skills")
	cleanRoot, _ := filepath.Abs(root)
	switch {
	case cleanRoot == wsSkills:
		return "workspace"
	case cleanRoot == localSkills:
		return "local"
	case strings.Contains(strings.ToLower(cleanRoot), ".claude"):
		return "claude"
	case strings.Contains(strings.ToLower(cleanRoot), ".agents"):
		return "agents"
	default:
		return "external"
	}
}

func scanSkillRoot(root, source string, filter skillFilter, seen map[string]bool) ([]Skill, error) {
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read skill directory %s: %w", root, err)
	}
	var out []Skill
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		skill, ok := readSkillEntry(filepath.Join(root, entry.Name(), "SKILL.md"), entry.Name(), source)
		if !ok || !filter.allows(skill.Name) || seen[skill.Name] {
			continue
		}
		seen[skill.Name] = true
		out = append(out, skill)
	}
	return out, nil
}

func readSkillEntry(skillFile, folderName, source string) (Skill, bool) {
	rawBytes, err := os.ReadFile(skillFile)
	if err != nil {
		return Skill{}, false
	}
	name, desc := parseFrontmatter(string(rawBytes), folderName)
	return Skill{Name: name, Description: desc, Source: source}, true
}

func parseFrontmatter(content, fallbackName string) (string, string) {
	name := strings.ToLower(strings.TrimSpace(fallbackName))
	var desc string
	for _, line := range extractFrontmatterLines(content) {
		k, v, ok := splitKeyValue(line)
		if !ok {
			continue
		}
		if k == "name" && v != "" {
			name = strings.ToLower(v)
		} else if k == "description" && v != "" {
			desc = v
		}
	}
	if desc == "" {
		desc = "Skill loaded from " + fallbackName
	}
	return name, desc
}

func extractFrontmatterLines(content string) []string {
	trimmed := strings.TrimLeft(content, " \t\r\n")
	if !strings.HasPrefix(trimmed, "---") {
		return nil
	}
	rest := strings.TrimLeft(strings.TrimPrefix(trimmed, "---"), " \t")
	rest = strings.TrimPrefix(strings.TrimPrefix(rest, "\r\n"), "\n")
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return nil
	}
	return strings.Split(rest[:endIdx], "\n")
}

func splitKeyValue(line string) (string, string, bool) {
	idx := strings.Index(line, ":")
	if idx <= 0 {
		return "", "", false
	}
	key := strings.ToLower(strings.TrimSpace(line[:idx]))
	val := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
	return key, val, true
}
