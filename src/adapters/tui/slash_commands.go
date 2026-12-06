package tui

import (
	"context"
	"fmt"
	"runtime"
	"strings"

	tuiconfig "assistant/src/adapters/tui/config"
	"assistant/src/gateway"
)

func (a *TUIAdapter) executeSlashCommand(ctx context.Context, cmd string) bool {
	trimmed := strings.TrimSpace(cmd)
	lower := strings.ToLower(trimmed)

	switch {
	case lower == "/exit" || lower == "/quit":
		return true

	case lower == "/clear":
		a.state.ClearMessages()
		a.state.AppendLog("SYS", "Conversation viewport cleared", false)

	case lower == "/session":
		a.state.mu.Lock()
		agent := a.state.ActiveAgent
		model := a.state.AssignedModel
		a.state.mu.Unlock()
		a.state.AppendMessage(RoleSystem, fmt.Sprintf("**Active Session:** `%s` · Agent: `@%s` · Model: `%s`", a.sessionID, agent, model))

	case lower == "/checkpoint":
		a.state.AppendMessage(RoleSystem, "Session snapshot saved for `"+a.sessionID+"`.")
		a.state.AppendLog("SYS", "Checkpoint saved", false)

	case lower == "/status":
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		daemonCount := 0
		if a.daemonProvider != nil {
			daemonCount = len(a.daemonProvider.ListDaemons())
		}
		stat := fmt.Sprintf("Goroutines: %d | Mem: %.2f MB | Daemons: %d",
			runtime.NumGoroutine(), float64(mem.Alloc)/(1024*1024), daemonCount)
		a.state.AppendMessage(RoleSystem, "**System Status:** "+stat)
		a.state.AppendLog("STATUS", stat, false)

	case lower == "/daemons" || lower == "/daemon" || lower == "/daemon list" || lower == "/daemon status":
		if a.daemonProvider != nil {
			list := a.daemonProvider.ListDaemons()
			var b strings.Builder
			b.WriteString(fmt.Sprintf("**Background Daemons (%d registered):**\n", len(list)))
			for _, d := range list {
				b.WriteString(fmt.Sprintf("- **%s** `[%s]` — %s\n", d.Name, d.State, d.Detail))
			}
			b.WriteString("\nControls: `/daemon start <name>`, `/daemon stop <name>`, `/daemon restart <name>`")
			a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
		} else {
			a.state.AppendMessage(RoleSystem, "No daemon provider attached.")
		}

	case lower == "/mails" || lower == "/mail" || lower == "/inbox" || lower == "/daemon mails":
		a.openMailsPane()

	case lower == "/mails close" || lower == "/mail close":
		a.state.mu.Lock()
		a.state.ShowMailsPane = false
		a.state.mu.Unlock()

	case lower == "/mails list" || lower == "/mail list":
		a.handleMailsListCommand()

	case strings.HasPrefix(lower, "/daemon restart "):
		a.handleDaemonAction(ctx, "restart", strings.TrimSpace(trimmed[len("/daemon restart "):]))
	case strings.HasPrefix(lower, "/daemon stop "):
		a.handleDaemonAction(ctx, "stop", strings.TrimSpace(trimmed[len("/daemon stop "):]))
	case strings.HasPrefix(lower, "/daemon start "):
		a.handleDaemonAction(ctx, "start", strings.TrimSpace(trimmed[len("/daemon start "):]))

	case lower == "/agents" || lower == "/agent list":
		a.handleAgentsListCommand()

	case lower == "/switch" || strings.HasPrefix(lower, "/switch ") || strings.HasPrefix(lower, "/agent switch "):
		var target string
		if strings.HasPrefix(lower, "/switch ") {
			target = strings.TrimSpace(trimmed[len("/switch "):])
		} else if strings.HasPrefix(lower, "/agent switch ") {
			target = strings.TrimSpace(trimmed[len("/agent switch "):])
		}
		a.handleSwitchAgent(target)

	case strings.HasPrefix(lower, "/agent enable "):
		a.handleAgentToggle(strings.TrimSpace(trimmed[len("/agent enable "):]), true)

	case strings.HasPrefix(lower, "/agent disable "):
		a.handleAgentToggle(strings.TrimSpace(trimmed[len("/agent disable "):]), false)

	case strings.HasPrefix(lower, "/agent model ") || strings.HasPrefix(lower, "/model set "):
		var argStr string
		if strings.HasPrefix(lower, "/agent model ") {
			argStr = strings.TrimSpace(trimmed[len("/agent model "):])
		} else {
			argStr = strings.TrimSpace(trimmed[len("/model set "):])
		}
		a.handleAgentSetModel(argStr)

	case lower == "/models" || lower == "/model list":
		a.handleModelsListCommand(ctx)

	case lower == "/personas" || lower == "/persona list":
		a.handlePersonasCommand("")

	case lower == "/persona" || strings.HasPrefix(lower, "/persona "):
		target := ""
		if strings.HasPrefix(lower, "/persona ") {
			target = strings.TrimSpace(trimmed[len("/persona "):])
		}
		a.handlePersonasCommand(target)

	case lower == "/voice" || strings.HasPrefix(lower, "/voice "):
		arg := ""
		if strings.HasPrefix(lower, "/voice ") {
			arg = strings.TrimSpace(trimmed[len("/voice "):])
		}
		a.handleVoiceCommand(arg)

	case lower == "/curiosity" || strings.HasPrefix(lower, "/curiosity ") || lower == "/audit" || strings.HasPrefix(lower, "/audit "):
		scope := ""
		if strings.HasPrefix(lower, "/curiosity") {
			scope = strings.TrimSpace(trimmed[len("/curiosity"):])
		} else {
			scope = strings.TrimSpace(trimmed[len("/audit"):])
		}
		if a.gw != nil {
			_ = a.gw.SetAgentStatus("curiosity", true)
			if err := a.gw.SetActiveAgent(a.sessionID, "curiosity"); err != nil {
				a.state.AppendMessage(RoleError, fmt.Sprintf("Failed to enter curiosity mode: %v", err))
				a.state.AppendLog("ERROR", err.Error(), true)
				return false
			}
		}
		a.state.mu.Lock()
		a.state.ActiveAgent = "curiosity"
		a.state.mu.Unlock()
		a.syncAssignedModel()
		a.state.AppendLog("SYS", "Entered Curiosity / Audit mode (@curiosity)", false)
		a.submitTurn(ctx, gateway.CuriosityPrompt(scope))

	case lower == "/quick" || strings.HasPrefix(lower, "/quick ") ||
		lower == "/standard" || strings.HasPrefix(lower, "/standard ") ||
		lower == "/deep" || strings.HasPrefix(lower, "/deep ") ||
		lower == "/extra-deep" || strings.HasPrefix(lower, "/extra-deep ") ||
		lower == "/extra_deep" || strings.HasPrefix(lower, "/extra_deep ") ||
		lower == "/extreme" || strings.HasPrefix(lower, "/extreme ") ||
		lower == "/council" || strings.HasPrefix(lower, "/council "):
		a.state.AppendLog("SYS", "Routing research command to @research", false)
		a.submitTurnForAgent(ctx, trimmed, "research")

	case strings.HasPrefix(lower, "/skill:") || strings.HasPrefix(lower, "/skill ") || lower == "/skills" || lower == "/skill":
		a.executeSkillCommand(ctx, trimmed)

	case lower == "/help":
		a.state.AppendMessage(RoleSystem, tuiconfig.HelpMarkdown)

	default:
		a.state.AppendMessage(RoleSystem, "Unknown command: `"+trimmed+"` (Type `/help` for options)")
	}
	return false
}
