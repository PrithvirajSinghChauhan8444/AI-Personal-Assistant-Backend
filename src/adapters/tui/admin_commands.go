package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"assistant/src/gateway"
)

func (a *TUIAdapter) handlePersonasCommand(target string) {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	clean := strings.ToLower(strings.TrimSpace(target))
	if clean != "" {
		chosen, err := a.gw.SetActivePersona(clean)
		if err != nil {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to switch persona: %v", err))
			return
		}
		a.state.AppendMessage(RoleSystem, fmt.Sprintf("Switched active persona to **`%s`** (%s) — live on next turn.", chosen.ID, chosen.Description))
		a.state.AppendLog("SYS", fmt.Sprintf("Switched persona to %s", chosen.ID), false)
		return
	}

	personas, activeID, err := a.gw.ListPersonas()
	if err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to load personas: %v", err))
		return
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("### Assistant Personas (Active: `%s`)\n", activeID))
	for _, p := range personas {
		tag := ""
		if p.Active {
			tag = " *(active)*"
		}
		b.WriteString(fmt.Sprintf("- **`%s`**%s — %s\n", p.ID, tag, p.Description))
	}
	b.WriteString("\nSwitch anytime: `/persona <name>`")
	a.state.AppendMessage(RoleSystem, b.String())
}

func (a *TUIAdapter) handleVoiceCommand(arg string) {
	action, engine, err := gateway.ParseVoiceCommand(arg)
	if err != nil {
		a.state.AppendMessage(RoleError, err.Error())
		return
	}

	a.turnMu.Lock()
	switch action {
	case "on":
		a.voiceEnabled = true
	case "off":
		a.voiceEnabled = false
	case "toggle":
		a.voiceEnabled = !a.voiceEnabled
	case "engine":
		if a.gw == nil {
			a.turnMu.Unlock()
			a.state.AppendMessage(RoleError, "Gateway not attached.")
			return
		}
		if _, updErr := a.gw.UpdateSpeechConfig(gateway.SpeechConfigUpdate{Engine: &engine}); updErr != nil {
			a.turnMu.Unlock()
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to update speech engine: %v", updErr))
			return
		}
		a.voiceEnabled = true
	}
	enabled := a.voiceEnabled
	a.turnMu.Unlock()

	status := "OFF"
	if enabled {
		status = "ON"
	}
	cfgInfo := ""
	if a.gw != nil {
		if cfg, cfgErr := a.gw.GetSpeechConfig(); cfgErr == nil {
			voice := cfg.VoiceKokoro
			if cfg.Engine == "piper" {
				voice = cfg.VoicePiper
			}
			cfgInfo = fmt.Sprintf(" (`%s` · `%s` · %.1fx)", cfg.Engine, voice, cfg.Speed)
		}
	}
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Auto-speak final responses: **%s**%s", status, cfgInfo))
	a.state.AppendLog("VOICE", fmt.Sprintf("Auto-speak %s%s", status, cfgInfo), false)
}

func (a *TUIAdapter) handleDaemonAction(ctx context.Context, action, name string) {
	if a.daemonProvider == nil {
		a.state.AppendMessage(RoleError, "No daemon provider attached.")
		return
	}
	var err error
	switch action {
	case "start":
		err = a.daemonProvider.StartDaemon(ctx, name)
	case "stop":
		err = a.daemonProvider.StopDaemon(ctx, name)
	case "restart":
		err = a.daemonProvider.RestartDaemon(ctx, name)
	}
	if err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to %s daemon `%s`: %v", action, name, err))
		return
	}
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Daemon `%s` %sed successfully.", name, action))
}

func (a *TUIAdapter) handleAgentsListCommand() {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	catalog, err := a.gw.GetAgentCatalog()
	if err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to load agent catalog: %v", err))
		return
	}
	keys := make([]string, 0, len(catalog.Agents))
	for k := range catalog.Agents {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(fmt.Sprintf("**Registered Agents (%d total, %d active):**\n", catalog.TotalAgents, catalog.ActiveAgents))
	for _, k := range keys {
		ag := catalog.Agents[k]
		stateStr := "active"
		if !ag.Enabled {
			stateStr = "disabled"
		}
		b.WriteString(fmt.Sprintf("- `@%s` `[%s]` · model: `%s`\n", ag.Identifier, stateStr, ag.AssignedModel))
	}
	a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
}

func (a *TUIAdapter) handleSwitchAgent(target string) {
	clean := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(target), "@"))
	if clean == "" {
		a.state.mu.Lock()
		cur := a.state.ActiveAgent
		a.state.mu.Unlock()
		a.state.AppendMessage(RoleSystem, fmt.Sprintf("Current target agent: `@%s`. Usage: `/switch <agent>` or `/switch auto`.", cur))
		return
	}
	if clean == "auto" || clean == "manager" || clean == "reset" || clean == "default" {
		a.state.mu.Lock()
		a.state.ActiveAgent = "manager"
		a.state.mu.Unlock()
		if a.gw != nil {
			_ = a.gw.SetActiveAgent(a.sessionID, "")
		}
		a.syncAssignedModel()
		a.state.AppendMessage(RoleSystem, "Switched target to `@manager` (automatic planner mode).")
		a.state.AppendLog("SYS", "Switched active agent to @manager", false)
		return
	}

	if a.gw != nil {
		catalog, err := a.gw.GetAgentCatalog()
		if err != nil {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to load catalog: %v", err))
			return
		}
		ag, ok := catalog.Agents[clean]
		if !ok {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Unknown agent `%s`. Type `/agents` to inspect available agents.", clean))
			return
		}
		if !ag.Enabled {
			_ = a.gw.SetAgentStatus(clean, true)
		}
		if err := a.gw.SetActiveAgent(a.sessionID, clean); err != nil {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to switch agent: %v", err))
			return
		}
	}

	a.state.mu.Lock()
	a.state.ActiveAgent = clean
	a.state.mu.Unlock()
	a.syncAssignedModel()
	msg := fmt.Sprintf("Switched active agent targeting to `@%s`", clean)
	a.state.AppendMessage(RoleSystem, msg)
	a.state.AppendLog("SYS", msg, false)
}

func (a *TUIAdapter) handleAgentToggle(agentID string, enable bool) {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	clean := strings.TrimPrefix(strings.TrimSpace(agentID), "@")
	if err := a.gw.SetAgentStatus(clean, enable); err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to update `@%s`: %v", clean, err))
		return
	}
	status := "enabled"
	if !enable {
		status = "disabled"
	}
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Agent `@%s` is now **%s**.", clean, status))
}

func (a *TUIAdapter) handleAgentSetModel(argStr string) {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	fields := strings.Fields(argStr)
	if len(fields) < 2 {
		a.state.AppendMessage(RoleSystem, "Usage: `/agent model <agent_id> <model_name>`")
		return
	}
	agentID := strings.TrimPrefix(fields[0], "@")
	modelName := fields[1]
	if err := a.gw.UpdateAgentModel(agentID, modelName); err != nil {
		a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to update model: %v", err))
		return
	}
	a.syncAssignedModel()
	a.state.AppendMessage(RoleSystem, fmt.Sprintf("Updated model for `@%s` to `%s`.", agentID, modelName))
	a.state.AppendLog("SYS", fmt.Sprintf("Model for @%s -> %s", agentID, modelName), false)
}

func (a *TUIAdapter) handleModelsListCommand(ctx context.Context) {
	if a.gw == nil {
		a.state.AppendMessage(RoleError, "Gateway not attached.")
		return
	}
	a.state.AppendLog("SYS", "Fetching Google GenAI model catalog...", false)
	go func() {
		models, err := a.gw.ListAvailableModels(ctx, false)
		if err != nil {
			a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to fetch models: %v", err))
			a.triggerRedraw()
			return
		}
		var b strings.Builder
		b.WriteString(fmt.Sprintf("**Available Models (%d):**\n", len(models)))
		for _, m := range models {
			b.WriteString(fmt.Sprintf("- `%s` (%s)\n", m.Name, m.DisplayName))
		}
		a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
		a.triggerRedraw()
	}()
}
