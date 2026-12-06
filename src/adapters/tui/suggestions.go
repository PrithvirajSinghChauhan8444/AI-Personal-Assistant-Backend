package tui

import (
	"sort"
	"strings"
	"unicode"

	"assistant/src/skills"
)

// SuggestionEngine provides type-ahead matching for slash commands and agent mentions.
type SuggestionEngine struct {
	baseCommands []SuggestionItem
	commands     []SuggestionItem
	agents       []SuggestionItem
}

// NewSuggestionEngine initializes default commands and known agent specialists.
func NewSuggestionEngine(agentIdentifiers []string) *SuggestionEngine {
	commands := []SuggestionItem{
		{Token: "/agent", Title: "Agent Admin", Description: "Manage agents: /agent model <id> <model>, enable, disable", Kind: KindSlashCommand},
		{Token: "/agents", Title: "Agents", Description: "List registered agents, active models, and tools", Kind: KindSlashCommand},
		{Token: "/audit", Title: "Audit Mode", Description: "Alias for /curiosity — audit PC, dirs, apps, bindings & expectations", Kind: KindSlashCommand},
		{Token: "/checkpoint", Title: "Checkpoint", Description: "Save an immediate state snapshot of the active session", Kind: KindSlashCommand},
		{Token: "/clear", Title: "Clear", Description: "Clear the conversation viewport", Kind: KindSlashCommand},
		{Token: "/council", Title: "Extra-Deep Council", Description: "Alias for /extra-deep — parallel Research Council", Kind: KindSlashCommand},
		{Token: "/curiosity", Title: "Curiosity Mode", Description: "Audit hardware, OS, desktop, dirs, apps & save to Memory Vault", Kind: KindSlashCommand},
		{Token: "/daemon", Title: "Daemon Admin", Description: "Control daemons: /daemon start|stop|restart <name>", Kind: KindSlashCommand},
		{Token: "/daemons", Title: "Daemons", Description: "List background supervisor daemons and status", Kind: KindSlashCommand},
		{Token: "/deep", Title: "Deep Research", Description: "Iterative multi-hop research with scratchpad & saved report", Kind: KindSlashCommand},
		{Token: "/exit", Title: "Exit", Description: "Safely restore terminal and exit session", Kind: KindSlashCommand},
		{Token: "/extra-deep", Title: "Extra-Deep Research", Description: "Parallel Research Council (/extra-deep --agents N --time M <topic>)", Kind: KindSlashCommand},
		{Token: "/extreme", Title: "Extra-Deep Research", Description: "Alias for /extra-deep — parallel Research Council", Kind: KindSlashCommand},
		{Token: "/help", Title: "Help", Description: "Show available commands, agents, and keybindings", Kind: KindSlashCommand},
		{Token: "/mails", Title: "Intercepted Mails", Description: "View emails intercepted by the background Gmail watcher daemon", Kind: KindSlashCommand},
		{Token: "/models", Title: "Models", Description: "List available Google GenAI models and assignments", Kind: KindSlashCommand},
		{Token: "/persona", Title: "Persona", Description: "View or switch active persona mid-chat (current, buddy, companion)", Kind: KindSlashCommand},
		{Token: "/personas", Title: "Personas", Description: "List available assistant personas", Kind: KindSlashCommand},
		{Token: "/quick", Title: "Quick Research", Description: "Fast single-query web lookup via @research", Kind: KindSlashCommand},
		{Token: "/quit", Title: "Quit", Description: "Safely restore terminal and exit session", Kind: KindSlashCommand},
		{Token: "/session", Title: "Session", Description: "Show active session ID and target agent", Kind: KindSlashCommand},
		{Token: "/skill", Title: "Use Skill", Description: "Select or run a skill: /skill:<name> [prompt] or /skill clear", Kind: KindSlashCommand},
		{Token: "/skills", Title: "Skills", Description: "List available SKILL.md skills", Kind: KindSlashCommand},
		{Token: "/standard", Title: "Standard Research", Description: "Balanced multi-source verification via @research", Kind: KindSlashCommand},
		{Token: "/status", Title: "Status", Description: "Inspect memory, goroutines, and gateway health", Kind: KindSlashCommand},
		{Token: "/switch", Title: "Switch Agent", Description: "Focus session on an agent (e.g. /switch browser, /switch auto)", Kind: KindSlashCommand},
		{Token: "/voice", Title: "Voice TTS", Description: "Toggle auto-speak for final responses (/voice on|off|kokoro|piper)", Kind: KindSlashCommand},
	}

	agentItems := []SuggestionItem{
		{Token: "@manager", Title: "Manager", Description: "Cognitive orchestrator & topological task planner (default)", Kind: KindAgentMention},
	}

	for _, id := range agentIdentifiers {
		clean := strings.ToLower(strings.TrimSpace(id))
		if clean == "" || clean == "manager" {
			continue
		}
		agentItems = append(agentItems, SuggestionItem{
			Token:       "@" + clean,
			Title:       strings.ToUpper(clean[:1]) + clean[1:],
			Description: "Direct prompt execution targeting @" + clean,
			Kind:        KindAgentMention,
		})
	}

	sort.Slice(commands, func(i, j int) bool { return commands[i].Token < commands[j].Token })
	sort.Slice(agentItems, func(i, j int) bool { return agentItems[i].Token < agentItems[j].Token })

	return &SuggestionEngine{
		baseCommands: append([]SuggestionItem(nil), commands...),
		commands:     commands,
		agents:       agentItems,
	}
}

// SetSkills registers /skill:<name> autocomplete entries for discovered skills.
func (e *SuggestionEngine) SetSkills(list []skills.Skill) {
	merged := make([]SuggestionItem, 0, len(e.baseCommands)+len(list))
	merged = append(merged, e.baseCommands...)
	for _, s := range list {
		name := strings.ToLower(strings.TrimSpace(s.Name))
		if name == "" {
			continue
		}
		desc := strings.TrimSpace(s.Description)
		if desc == "" {
			desc = "Run turn with skill " + name
		}
		merged = append(merged, SuggestionItem{
			Token:       "/skill:" + name,
			Title:       name,
			Description: desc,
			Kind:        KindSlashCommand,
		})
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].Token < merged[j].Token })
	e.commands = merged
}

// Query finds all matching items given the full input text and the cursor position.
// It returns the list of matches, the active prefix word, and the start index of that word.
func (e *SuggestionEngine) Query(input []rune, cursor int) (matches []SuggestionItem, prefix string, wordStart int) {
	if cursor < 0 || cursor > len(input) {
		cursor = len(input)
	}

	wordStart = cursor
	for wordStart > 0 && !unicode.IsSpace(input[wordStart-1]) {
		wordStart--
	}

	currentWord := string(input[wordStart:cursor])
	if currentWord == "" {
		return nil, "", wordStart
	}

	// Match Slash Commands only when typing the first token
	if strings.HasPrefix(currentWord, "/") && wordStart == 0 {
		return filterByPrefix(e.commands, currentWord), currentWord, wordStart
	}

	// Match Agent Mentions anywhere
	if strings.HasPrefix(currentWord, "@") {
		return filterByPrefix(e.agents, currentWord), currentWord, wordStart
	}

	return nil, "", wordStart
}

func filterByPrefix(pool []SuggestionItem, prefix string) []SuggestionItem {
	lowerPrefix := strings.ToLower(prefix)
	var result []SuggestionItem
	for _, item := range pool {
		if strings.HasPrefix(strings.ToLower(item.Token), lowerPrefix) {
			result = append(result, item)
		}
	}
	return result
}
