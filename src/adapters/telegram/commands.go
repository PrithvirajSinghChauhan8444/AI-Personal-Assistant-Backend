package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"assistant/src/adapters/cli"
	"assistant/src/gateway"
	"github.com/google/uuid"
)

func (s *BotService) sendHTML(ctx context.Context, chatID int64, text string) {
	chunks := ChunkTelegramHTML(text, s.maxMessageLength)
	for _, chunk := range chunks {
		_, _ = s.client.SendMessage(ctx, chatID, chunk)
	}
}

func (s *BotService) handleStatusCommand(ctx context.Context, chatID int64, threadID int) {
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	activeAgent := "auto"
	assignedModel := "default"
	if s.gw != nil {
		activeAgent = s.gw.GetActiveAgent(sessionID)
		targetForModel := activeAgent
		if targetForModel == "" || targetForModel == "auto" {
			targetForModel = "manager"
		}
		if catalog, err := s.gw.GetAgentCatalog(); err == nil && catalog != nil {
			if ag, ok := catalog.Agents[targetForModel]; ok && ag.AssignedModel != "" {
				assignedModel = ag.AssignedModel
			}
		}
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	daemonSummary := "none"
	if s.daemonProvider != nil {
		daemons := s.daemonProvider.ListDaemons()
		running := 0
		for _, d := range daemons {
			if d.Active {
				running++
			}
		}
		daemonSummary = fmt.Sprintf("%d/%d active", running, len(daemons))
	}

	var sb strings.Builder
	snap, err := s.gw.GetSnapshot(sessionID)
	if err == nil && snap != nil {
		worker := snap.ActiveAgent
		tool := ""
		if snap.ActiveAction != nil {
			tool = snap.ActiveAction.Name
		}
		planText := ""
		if snap.Plan != nil {
			planText = fmt.Sprintf("%d subtasks planned", len(snap.Plan.SubTasks))
		}
		sb.WriteString(FormatStatusHTML(snap.Phase, planText, worker, "", tool))
		sb.WriteString("\n")
	} else {
		sb.WriteString("💤 <b>Execution State:</b> <code>IDLE</code>\n")
	}

	sb.WriteString("📊 <b>System &amp; Session Vitals</b>\n")
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	sb.WriteString(fmt.Sprintf("• <b>Session:</b> <code>%s</code>\n", html.EscapeString(sessionID)))
	sb.WriteString(fmt.Sprintf("• <b>Target Agent:</b> <code>@%s</code>\n", html.EscapeString(activeAgent)))
	sb.WriteString(fmt.Sprintf("• <b>Assigned Model:</b> <code>%s</code>\n", html.EscapeString(assignedModel)))
	sb.WriteString(fmt.Sprintf("• <b>Goroutines:</b> %d\n", runtime.NumGoroutine()))
	sb.WriteString(fmt.Sprintf("• <b>Memory:</b> %.2f MB alloc / %.2f MB sys (GC: %d)\n",
		float64(mem.Alloc)/(1024*1024), float64(mem.Sys)/(1024*1024), mem.NumGC))
	sb.WriteString(fmt.Sprintf("• <b>Daemons:</b> %s", html.EscapeString(daemonSummary)))

	_, _ = s.client.SendMessage(ctx, chatID, sb.String())
}

func (s *BotService) handleCancelCommand(ctx context.Context, chatID int64, threadID int) {
	if s.cancelActiveTurn(chatID, threadID) {
		_, _ = s.client.SendMessage(ctx, chatID, "🛑 <b>Turn Cancelled</b>\nThe in-flight turn has been aborted.")
		return
	}
	_, _ = s.client.SendMessage(ctx, chatID, "ℹ️ No active turn is currently running in this chat.")
}

func (s *BotService) handleSwitchCommand(ctx context.Context, chatID int64, threadID int, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	s.ensureAutonomousConsumer(sessionID)

	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		cur := s.gw.GetActiveAgent(sessionID)
		msg := fmt.Sprintf("🎯 <b>Active Target Agent:</b> <code>@%s</code>\n\nUsage: <code>/switch &lt;agent&gt;</code> (e.g. <code>/switch browser</code>, <code>/switch system</code>, <code>/switch auto</code>)",
			html.EscapeString(cur))
		_, _ = s.client.SendMessage(ctx, chatID, msg)
		return
	}

	clean := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(args[0]), "@"))
	if clean == "auto" || clean == "manager" || clean == "reset" || clean == "default" {
		if err := s.gw.SetActiveAgent(sessionID, ""); err != nil {
			_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to switch agent:</b> %s", html.EscapeString(err.Error())))
			return
		}
		_, _ = s.client.SendMessage(ctx, chatID, "✔ Switched session to <code>@manager</code> automatic planner mode.")
		return
	}

	catalog, err := s.gw.GetAgentCatalog()
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to load agent catalog:</b> %s", html.EscapeString(err.Error())))
		return
	}
	ag, ok := catalog.Agents[clean]
	if !ok {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("❌ Unknown agent <code>%s</code>. Send <b>/agents</b> to see available agents.", html.EscapeString(clean)))
		return
	}
	if !ag.Enabled {
		_ = s.gw.SetAgentStatus(clean, true)
	}
	if err := s.gw.SetActiveAgent(sessionID, clean); err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to switch agent:</b> %s", html.EscapeString(err.Error())))
		return
	}

	msg := fmt.Sprintf("✔ <b>Targeted Agent:</b> <code>@%s</code>\n• <b>Assigned Model:</b> <code>%s</code>\n\n<i>All subsequent messages will go directly to @%s. Use <code>/switch auto</code> to return to manager planning.</i>",
		html.EscapeString(clean), html.EscapeString(ag.AssignedModel), html.EscapeString(clean))
	_, _ = s.client.SendMessage(ctx, chatID, msg)
}

func (s *BotService) handleAgentsListCommand(ctx context.Context, chatID int64, threadID int) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	catalog, err := s.gw.GetAgentCatalog()
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to load agent catalog:</b> %s", html.EscapeString(err.Error())))
		return
	}
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	activeAgent := s.gw.GetActiveAgent(sessionID)

	keys := make([]string, 0, len(catalog.Agents))
	for k := range catalog.Agents {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🤖 <b>Registered Agent Swarm</b> (%d total, %d active)\n", catalog.TotalAgents, catalog.ActiveAgents))
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	for _, k := range keys {
		ag := catalog.Agents[k]
		icon := "✅"
		if !ag.Enabled {
			icon = "⏸"
		}
		tags := ""
		if ag.IsCore {
			tags += " [CORE]"
		}
		if strings.EqualFold(activeAgent, k) || ((activeAgent == "" || activeAgent == "auto") && k == "manager") {
			tags += " ◄ <i>ACTIVE</i>"
		}
		sb.WriteString(fmt.Sprintf("%s <code>@%s</code> — <code>%s</code>%s\n",
			icon, html.EscapeString(ag.Identifier), html.EscapeString(ag.AssignedModel), tags))
		if len(ag.DeclaredTools) > 0 {
			sb.WriteString(fmt.Sprintf("   <i>%d tools:</i> %s\n", len(ag.DeclaredTools), html.EscapeString(strings.Join(ag.DeclaredTools, ", "))))
		}
	}
	sb.WriteString("\nSwitch: <code>/switch &lt;agent&gt;</code> · Model: <code>/model set &lt;agent&gt; &lt;model&gt;</code>")
	s.sendHTML(ctx, chatID, sb.String())
}

func (s *BotService) handleAgentCommand(ctx context.Context, chatID int64, threadID int, args []string) {
	if len(args) == 0 {
		s.sendAgentUsage(ctx, chatID)
		return
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]

	switch sub {
	case "list", "ls":
		s.handleAgentsListCommand(ctx, chatID, threadID)
	case "switch", "use", "target":
		s.handleSwitchCommand(ctx, chatID, threadID, rest)
	case "enable":
		s.handleAgentToggleCommand(ctx, chatID, rest, true)
	case "disable":
		s.handleAgentToggleCommand(ctx, chatID, rest, false)
	case "model":
		s.handleSetModelCommand(ctx, chatID, rest)
	default:
		s.sendAgentUsage(ctx, chatID)
	}
}

func (s *BotService) sendAgentUsage(ctx context.Context, chatID int64) {
	usage := `🤖 <b>Agent Management Usage</b>
━━━━━━━━━━━━━━━━━━━━━━━━━━
• <code>/agents</code> or <code>/agent list</code>
• <code>/switch &lt;agent|auto&gt;</code> or <code>/agent switch &lt;agent&gt;</code>
• <code>/agent enable &lt;id&gt;</code>
• <code>/agent disable &lt;id&gt;</code>
• <code>/agent model &lt;id&gt; &lt;model&gt;</code>`
	_, _ = s.client.SendMessage(ctx, chatID, usage)
}

func (s *BotService) handleAgentToggleCommand(ctx context.Context, chatID int64, args []string, enable bool) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		verb := "enable"
		if !enable {
			verb = "disable"
		}
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("Usage: <code>/agent %s &lt;agent_id&gt;</code>", verb))
		return
	}
	agentID := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(args[0]), "@"))
	if err := s.gw.SetAgentStatus(agentID, enable); err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to update @%s:</b> %s", html.EscapeString(agentID), html.EscapeString(err.Error())))
		return
	}
	state := "enabled"
	if !enable {
		state = "disabled"
	}
	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("✔ Agent <code>@%s</code> is now <b>%s</b>.", html.EscapeString(agentID), state))
}

func (s *BotService) handleModelCommand(ctx context.Context, chatID int64, args []string) {
	if len(args) == 0 {
		s.sendModelUsage(ctx, chatID)
		return
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]

	switch sub {
	case "list", "ls":
		s.handleModelsListCommand(ctx, chatID)
	case "set":
		s.handleSetModelCommand(ctx, chatID, rest)
	default:
		s.sendModelUsage(ctx, chatID)
	}
}

func (s *BotService) sendModelUsage(ctx context.Context, chatID int64) {
	usage := `🧠 <b>Model Management Usage</b>
━━━━━━━━━━━━━━━━━━━━━━━━━━
• <code>/models</code> or <code>/model list</code> — List available Google GenAI models
• <code>/model set &lt;agent&gt; &lt;model&gt;</code> — Assign model to an agent
Example: <code>/model set manager gemini-2.5-flash</code>`
	_, _ = s.client.SendMessage(ctx, chatID, usage)
}

func (s *BotService) handleModelsListCommand(ctx context.Context, chatID int64) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	statusID, _ := s.client.SendMessage(ctx, chatID, "🌐 <i>Fetching available Google GenAI models...</i>")
	models, err := s.gw.ListAvailableModels(ctx, false)
	if err != nil {
		errText := fmt.Sprintf("⚠️ <b>Failed to fetch models:</b> %s", html.EscapeString(err.Error()))
		if statusID > 0 {
			_ = s.client.EditMessageText(ctx, chatID, statusID, errText)
		} else {
			_, _ = s.client.SendMessage(ctx, chatID, errText)
		}
		return
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🌐 <b>Available Google GenAI Models (%d)</b>\n", len(models)))
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	for _, m := range models {
		inTokens := fmt.Sprintf("%dK", m.InputTokenLimit/1024)
		if m.InputTokenLimit >= 1048576 {
			inTokens = fmt.Sprintf("%dM", m.InputTokenLimit/1048576)
		}
		think := ""
		if m.Thinking {
			think = " · 🧠 thinking"
		}
		sb.WriteString(fmt.Sprintf("• <code>%s</code> (%s, %s%s)\n",
			html.EscapeString(m.Name), html.EscapeString(m.DisplayName), inTokens, think))
	}
	sb.WriteString("\nSwitch model: <code>/model set &lt;agent&gt; &lt;model&gt;</code>")

	chunks := ChunkTelegramHTML(sb.String(), s.maxMessageLength)
	if len(chunks) > 0 && statusID > 0 {
		_ = s.client.EditMessageText(ctx, chatID, statusID, chunks[0])
		for _, extra := range chunks[1:] {
			_, _ = s.client.SendMessage(ctx, chatID, extra)
		}
	} else {
		s.sendHTML(ctx, chatID, sb.String())
	}
}

func (s *BotService) handleSetModelCommand(ctx context.Context, chatID int64, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	if len(args) < 2 {
		_, _ = s.client.SendMessage(ctx, chatID, "Usage: <code>/model set &lt;agent_id&gt; &lt;model_name&gt;</code>\nExample: <code>/model set manager gemini-2.5-flash</code>")
		return
	}
	agentID := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(args[0]), "@"))
	modelName := strings.TrimSpace(args[1])

	if err := s.gw.UpdateAgentModel(agentID, modelName); err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to update model:</b> %s", html.EscapeString(err.Error())))
		return
	}
	normalized := modelName
	if !strings.Contains(normalized, ":") {
		normalized = "google:" + normalized
	}
	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("✔ Updated model for <code>@%s</code> to <code>%s</code> in <code>config/agents.json</code>.",
		html.EscapeString(agentID), html.EscapeString(normalized)))
}

func (s *BotService) handleCuriosityCommand(ctx context.Context, chatID int64, userID int64, threadID int, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	s.ensureAutonomousConsumer(sessionID)

	_ = s.gw.SetAgentStatus("curiosity", true)
	if err := s.gw.SetActiveAgent(sessionID, "curiosity"); err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to enter curiosity mode:</b> %s", html.EscapeString(err.Error())))
		return
	}

	_, _ = s.client.SendMessage(ctx, chatID, "🔍 <b>Entered Curiosity / System Audit Mode</b> (<code>@curiosity</code>)\n<i>Subsequent replies stay in @curiosity until <code>/switch auto</code>.</i>")

	scope := strings.Join(args, " ")
	prompt := cli.BuildCuriosityPrompt(scope)
	s.startTurnAsync(ctx, chatID, userID, threadID, sessionID, prompt)
}

func (s *BotService) handleSessionCommand(ctx context.Context, chatID int64, threadID int) {
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	activeAgent := "auto"
	assignedModel := "default"
	title := ""
	msgCount := 0
	pendingCount := 0

	if s.gw != nil {
		activeAgent = s.gw.GetActiveAgent(sessionID)
		targetForModel := activeAgent
		if targetForModel == "" || targetForModel == "auto" {
			targetForModel = "manager"
		}
		if catalog, err := s.gw.GetAgentCatalog(); err == nil && catalog != nil {
			if ag, ok := catalog.Agents[targetForModel]; ok && ag.AssignedModel != "" {
				assignedModel = ag.AssignedModel
			}
		}
		if detail, err := s.gw.GetSession(ctx, sessionID, 0); err == nil && detail != nil {
			title = detail.Session.Title
			msgCount = detail.Session.MessageCount
			pendingCount = len(detail.PendingCheckpoints)
		}
	}

	var sb strings.Builder
	sb.WriteString("🗂 <b>Active Session</b>\n")
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	sb.WriteString(fmt.Sprintf("• <b>Session ID:</b> <code>%s</code>\n", html.EscapeString(sessionID)))
	if title != "" {
		sb.WriteString(fmt.Sprintf("• <b>Title:</b> %s\n", html.EscapeString(title)))
	}
	sb.WriteString(fmt.Sprintf("• <b>Target Agent:</b> <code>@%s</code>\n", html.EscapeString(activeAgent)))
	sb.WriteString(fmt.Sprintf("• <b>Model:</b> <code>%s</code>\n", html.EscapeString(assignedModel)))
	if msgCount > 0 || pendingCount > 0 {
		sb.WriteString(fmt.Sprintf("• <b>Messages:</b> %d | <b>Pending HITL:</b> %d\n", msgCount, pendingCount))
	}
	_, _ = s.client.SendMessage(ctx, chatID, sb.String())
}

func (s *BotService) handleSessionsListCommand(ctx context.Context, chatID int64, userID int64, threadID int) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	currentID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	tgUser := fmt.Sprintf("telegram:%d", userID)

	sessions, err := s.gw.ListSessions(ctx, gateway.SessionListFilter{
		UserID:  tgUser,
		Channel: gateway.ClientTypeTelegram,
		Limit:   15,
	})
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to list sessions:</b> %s", html.EscapeString(err.Error())))
		return
	}
	if len(sessions) == 0 {
		// Retry without UserID filter in case sessions were created by another channel/user ID
		sessions, err = s.gw.ListSessions(ctx, gateway.SessionListFilter{Limit: 15})
		if err != nil {
			_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to list sessions:</b> %s", html.EscapeString(err.Error())))
			return
		}
	}
	if len(sessions) == 0 {
		_, _ = s.client.SendMessage(ctx, chatID, "ℹ️ No saved sessions found yet.")
		return
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("🗂 <b>Saved Sessions (%d)</b>\n", len(sessions)))
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	for _, sess := range sessions {
		marker := "•"
		if sess.SessionID == currentID {
			marker = "✅"
		}
		title := sess.Title
		if title == "" {
			title = "Untitled"
		}
		agent := sess.ActiveAgent
		if agent == "" {
			agent = "auto"
		}
		pendingTag := ""
		if sess.PendingApprovals > 0 {
			pendingTag = fmt.Sprintf(" · ⏸ %d HITL", sess.PendingApprovals)
		}
		sb.WriteString(fmt.Sprintf("%s <code>%s</code> — <b>%s</b>\n   <i>@%s · %d msgs%s · %s</i>\n",
			marker,
			html.EscapeString(sess.SessionID),
			html.EscapeString(title),
			html.EscapeString(agent),
			sess.MessageCount,
			pendingTag,
			sess.UpdatedAt.Local().Format("Jan 02 15:04"),
		))
	}
	sb.WriteString("\nResume: <code>/resume &lt;session_id&gt;</code>")
	s.sendHTML(ctx, chatID, sb.String())
}

func (s *BotService) handleResumeCommand(ctx context.Context, chatID int64, userID int64, threadID int, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	tgUser := fmt.Sprintf("telegram:%d", userID)

	var (
		res *gateway.SessionSwitchResult
		err error
	)
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		targetID := strings.TrimSpace(args[0])
		res, err = s.gw.SwitchSession(ctx, gateway.SwitchSessionRequest{
			SessionID:       targetID,
			UserID:          tgUser,
			Channel:         gateway.ClientTypeTelegram,
			HistoryLimit:    5,
			RestoreArchived: true,
		})
	} else {
		res, err = s.gw.ResumeLatestSession(ctx, tgUser, gateway.ClientTypeTelegram, 5)
	}

	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to resume session:</b> %s", html.EscapeString(err.Error())))
		return
	}

	s.cancelActiveTurn(chatID, threadID)
	s.sessionMgr.SetActiveSession(chatID, threadID, res.Session.SessionID)
	s.ensureAutonomousConsumer(res.Session.SessionID)

	var sb strings.Builder
	sb.WriteString("🔄 <b>Session Resumed</b>\n")
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	sb.WriteString(fmt.Sprintf("• <b>Session ID:</b> <code>%s</code>\n", html.EscapeString(res.Session.SessionID)))
	if res.Session.Title != "" {
		sb.WriteString(fmt.Sprintf("• <b>Title:</b> %s\n", html.EscapeString(res.Session.Title)))
	}
	agent := res.ActiveAgent
	if agent == "" {
		agent = "auto"
	}
	sb.WriteString(fmt.Sprintf("• <b>Target Agent:</b> <code>@%s</code>\n", html.EscapeString(agent)))
	sb.WriteString(fmt.Sprintf("• <b>Messages:</b> %d\n", res.Session.MessageCount))

	if len(res.History) > 0 {
		sb.WriteString("\n<b>Recent Context:</b>\n")
		for _, m := range res.History {
			snippet := truncateForTelegram(strings.TrimSpace(m.Content), 120)
			sb.WriteString(fmt.Sprintf("• <b>%s:</b> %s\n", html.EscapeString(m.Role), html.EscapeString(snippet)))
		}
	}
	if len(res.PendingCheckpoints) > 0 {
		cp := res.PendingCheckpoints[0]
		s.sessionMgr.SetPendingHITL(chatID, cp.RequestID)
		sb.WriteString(fmt.Sprintf("\n⏸ <b>Pending HITL:</b> <code>%s</code> (%s)\nUse <code>/approve</code> or <code>/deny</code>.",
			html.EscapeString(cp.PendingToolName), html.EscapeString(cp.RequestID)))
	}

	s.sendHTML(ctx, chatID, sb.String())
}

func (s *BotService) handleHistoryCommand(ctx context.Context, chatID int64, threadID int, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	limit := 10
	if len(args) > 0 {
		if parsed, err := strconv.Atoi(strings.TrimSpace(args[0])); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if limit > 30 {
		limit = 30
	}

	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	msgs, err := s.gw.GetSessionHistory(ctx, sessionID, limit)
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to load history:</b> %s", html.EscapeString(err.Error())))
		return
	}
	if len(msgs) == 0 {
		_, _ = s.client.SendMessage(ctx, chatID, "ℹ️ No messages recorded in this session yet.")
		return
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📜 <b>Session History</b> (last %d)\n", len(msgs)))
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	for _, m := range msgs {
		roleLabel := m.Role
		if m.AgentName != "" {
			roleLabel = fmt.Sprintf("%s/%s", m.Role, m.AgentName)
		}
		sb.WriteString(fmt.Sprintf("<b>[%s]</b> %s\n\n",
			html.EscapeString(roleLabel),
			html.EscapeString(truncateForTelegram(strings.TrimSpace(m.Content), 350)),
		))
	}
	s.sendHTML(ctx, chatID, sb.String())
}

func (s *BotService) handleRenameCommand(ctx context.Context, chatID int64, threadID int, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	title := strings.TrimSpace(strings.Join(args, " "))
	if title == "" {
		_, _ = s.client.SendMessage(ctx, chatID, "Usage: <code>/rename &lt;new session title&gt;</code>")
		return
	}
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	info, err := s.gw.RenameSession(ctx, sessionID, title)
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to rename session:</b> %s", html.EscapeString(err.Error())))
		return
	}
	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("✔ Session <code>%s</code> renamed to <b>%s</b>.",
		html.EscapeString(info.SessionID), html.EscapeString(info.Title)))
}

func (s *BotService) handleForkCommand(ctx context.Context, chatID int64, userID int64, threadID int, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	var upToMsgID int64
	if len(args) > 0 {
		parsed, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
		if err != nil {
			_, _ = s.client.SendMessage(ctx, chatID, "Usage: <code>/fork [up_to_message_id]</code>")
			return
		}
		upToMsgID = parsed
	}

	sourceID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	forked, err := s.gw.ForkSession(ctx, gateway.ForkSessionRequest{
		SourceSessionID: sourceID,
		UserID:          fmt.Sprintf("telegram:%d", userID),
		Channel:         gateway.ClientTypeTelegram,
		UpToMessageID:   upToMsgID,
	})
	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to fork session:</b> %s", html.EscapeString(err.Error())))
		return
	}

	s.cancelActiveTurn(chatID, threadID)
	s.sessionMgr.SetActiveSession(chatID, threadID, forked.SessionID)
	s.ensureAutonomousConsumer(forked.SessionID)

	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("🌿 <b>Session Forked</b>\nSwitched from <code>%s</code> to new branch <code>%s</code> (%d messages copied).",
		html.EscapeString(sourceID), html.EscapeString(forked.SessionID), forked.MessageCount))
}

func (s *BotService) handleArchiveCommand(ctx context.Context, chatID int64, threadID int, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	activeID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	targetID := activeID
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		targetID = strings.TrimSpace(args[0])
	}

	if err := s.gw.ArchiveSession(ctx, targetID); err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to archive session:</b> %s", html.EscapeString(err.Error())))
		return
	}

	if targetID == activeID {
		s.cancelActiveTurn(chatID, threadID)
		newID := s.sessionMgr.ResetTopicSession(chatID, threadID)
		s.ensureAutonomousConsumer(newID)
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("📦 Archived session <code>%s</code>.\nStarted fresh session: <code>%s</code>.",
			html.EscapeString(targetID), html.EscapeString(newID)))
		return
	}
	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("📦 Archived session <code>%s</code>.", html.EscapeString(targetID)))
}

func (s *BotService) handleDeleteCommand(ctx context.Context, chatID int64, threadID int, args []string) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		_, _ = s.client.SendMessage(ctx, chatID, "Usage: <code>/delete &lt;session_id&gt;</code>\nUse <code>/sessions</code> to find the session ID.")
		return
	}
	targetID := strings.TrimSpace(args[0])
	activeID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)

	if err := s.gw.DeleteSession(ctx, targetID); err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Failed to delete session:</b> %s", html.EscapeString(err.Error())))
		return
	}

	if targetID == activeID {
		s.cancelActiveTurn(chatID, threadID)
		newID := s.sessionMgr.ResetTopicSession(chatID, threadID)
		s.ensureAutonomousConsumer(newID)
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("🗑 Deleted active session <code>%s</code>.\nStarted fresh session: <code>%s</code>.",
			html.EscapeString(targetID), html.EscapeString(newID)))
		return
	}
	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("🗑 Permanently deleted session <code>%s</code>.", html.EscapeString(targetID)))
}

func (s *BotService) handleCheckpointCommand(ctx context.Context, chatID int64, threadID int) {
	if s.gw == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> Gateway not attached.")
		return
	}
	sessionID := s.sessionMgr.GetOrCreateTopicSession(chatID, threadID)
	activeAgent := s.gw.GetActiveAgent(sessionID)

	// Best-effort persist current active agent snapshot if session exists in DB
	_, saveErr := s.gw.SaveSessionState(ctx, sessionID, gateway.SessionStateUpdate{
		ActiveAgent: &activeAgent,
	})

	cps, cpErr := s.gw.GetPendingCheckpoints(ctx, sessionID)

	var sb strings.Builder
	sb.WriteString("📌 <b>Session Checkpoint</b>\n")
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	sb.WriteString(fmt.Sprintf("• <b>Session:</b> <code>%s</code>\n", html.EscapeString(sessionID)))
	if saveErr == nil {
		sb.WriteString("• <b>State Snapshot:</b> Saved to store\n")
	}
	if cpErr != nil {
		sb.WriteString(fmt.Sprintf("• <b>Pending HITL:</b> Unavailable (%s)\n", html.EscapeString(cpErr.Error())))
		_, _ = s.client.SendMessage(ctx, chatID, sb.String())
		return
	}

	if len(cps) == 0 {
		sb.WriteString("• <b>Pending HITL Checkpoints:</b> None")
		_, _ = s.client.SendMessage(ctx, chatID, sb.String())
		return
	}

	sb.WriteString(fmt.Sprintf("• <b>Pending HITL Checkpoints:</b> %d\n", len(cps)))
	var rows [][]InlineKeyboardButton
	for _, cp := range cps {
		mode := "persisted"
		if cp.IsLiveInMemory {
			mode = "live"
		}
		sb.WriteString(fmt.Sprintf("  - <code>%s</code> · tool: <code>%s</code> (%s)\n",
			html.EscapeString(cp.RequestID), html.EscapeString(cp.PendingToolName), mode))
		rows = append(rows, []InlineKeyboardButton{
			{Text: "✅ Approve " + cp.PendingToolName, CallbackData: "hitl:approve:" + cp.RequestID},
			{Text: "❌ Deny " + cp.PendingToolName, CallbackData: "hitl:deny:" + cp.RequestID},
		})
	}
	s.sessionMgr.SetPendingHITL(chatID, cps[0].RequestID)
	_, _ = s.client.SendMessageWithMarkup(ctx, chatID, sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (s *BotService) handleDaemonsListCommand(ctx context.Context, chatID int64) {
	if s.daemonProvider == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "ℹ️ No background daemon supervisor attached to this Telegram instance.")
		return
	}
	daemons := s.daemonProvider.ListDaemons()
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("⚙️ <b>Background Daemons (%d)</b>\n", len(daemons)))
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	for _, d := range daemons {
		icon := "○"
		if d.Active {
			icon = "●"
		}
		sb.WriteString(fmt.Sprintf("%s <b>%s</b> [<code>%s</code>]\n   <i>%s</i>\n",
			icon, html.EscapeString(d.Name), html.EscapeString(d.State), html.EscapeString(d.Detail)))
	}
	sb.WriteString("\nControls: <code>/daemon start|stop|restart &lt;name&gt;</code>")
	_, _ = s.client.SendMessage(ctx, chatID, sb.String())
}

func (s *BotService) handleDaemonCommand(ctx context.Context, chatID int64, args []string) {
	if len(args) == 0 {
		s.handleDaemonsListCommand(ctx, chatID)
		return
	}
	action := strings.ToLower(strings.TrimSpace(args[0]))
	if action == "list" || action == "status" {
		s.handleDaemonsListCommand(ctx, chatID)
		return
	}
	if s.daemonProvider == nil {
		_, _ = s.client.SendMessage(ctx, chatID, "⚠️ <b>Error:</b> No daemon provider attached.")
		return
	}
	if len(args) < 2 || strings.TrimSpace(args[1]) == "" {
		_, _ = s.client.SendMessage(ctx, chatID, "Usage: <code>/daemon start|stop|restart &lt;name&gt;</code>")
		return
	}
	target := strings.TrimSpace(args[1])

	var (
		err  error
		past string
	)
	switch action {
	case "start":
		err = s.daemonProvider.StartDaemon(ctx, target)
		past = "started"
	case "stop":
		err = s.daemonProvider.StopDaemon(ctx, target)
		past = "stopped"
	case "restart":
		err = s.daemonProvider.RestartDaemon(ctx, target)
		past = "restarted"
	default:
		_, _ = s.client.SendMessage(ctx, chatID, "Usage: <code>/daemon list|start|stop|restart &lt;name&gt;</code>")
		return
	}

	if err != nil {
		_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("⚠️ <b>Daemon %s failed for <code>%s</code>:</b> %s",
			html.EscapeString(action), html.EscapeString(target), html.EscapeString(err.Error())))
		return
	}
	_, _ = s.client.SendMessage(ctx, chatID, fmt.Sprintf("✔ Daemon <code>%s</code> %s successfully.",
		html.EscapeString(target), past))
}

func (s *BotService) sendQuotaFallbackPrompt(ctx context.Context, chatID int64, threadID int, sessionID, prompt, errMsg string) {
	if s.gw == nil {
		return
	}
	targetAgent := s.gw.GetActiveAgent(sessionID)
	if targetAgent == "" || targetAgent == "auto" {
		targetAgent = "manager"
	}

	fallbackModels := s.loadFallbackModels()
	if len(fallbackModels) == 0 {
		return
	}

	entryID := uuid.NewString()[:8]
	s.sessionMgr.SetPendingQuota(&PendingQuotaFallback{
		ID:          entryID,
		ChatID:      chatID,
		ThreadID:    threadID,
		SessionID:   sessionID,
		TargetAgent: targetAgent,
		Prompt:      prompt,
		Models:      fallbackModels,
		CreatedAt:   time.Now().UTC(),
	})

	var sb strings.Builder
	sb.WriteString("⚠️ <b>Rate Limit / Quota Exceeded</b>\n")
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	sb.WriteString(fmt.Sprintf("• <b>Agent:</b> <code>@%s</code>\n", html.EscapeString(targetAgent)))
	sb.WriteString(fmt.Sprintf("• <b>Reason:</b> %s\n\n", html.EscapeString(truncateForTelegram(errMsg, 180))))
	sb.WriteString("Select a fallback model below to switch and retry your prompt:")

	rows := make([][]InlineKeyboardButton, 0, len(fallbackModels)+1)
	for i, model := range fallbackModels {
		label := "🔄 " + model
		if i == 0 {
			label = "⭐ " + model
		}
		rows = append(rows, []InlineKeyboardButton{
			{
				Text:         label,
				CallbackData: fmt.Sprintf("quota:pick:%s:%d", entryID, i),
			},
		})
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: "❌ Cancel", CallbackData: fmt.Sprintf("quota:cancel:%s", entryID)},
	})

	_, _ = s.client.SendMessageWithMarkup(ctx, chatID, sb.String(), &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (s *BotService) handleQuotaCallback(ctx context.Context, cb *CallbackQuery, data string) {
	parts := strings.Split(data, ":")
	if len(parts) < 3 {
		_ = s.client.AnswerCallbackQuery(ctx, cb.ID, "Invalid quota action")
		return
	}
	action := parts[1]
	entryID := parts[2]

	entry, ok := s.sessionMgr.GetPendingQuota(entryID)
	if !ok || entry == nil {
		_ = s.client.AnswerCallbackQuery(ctx, cb.ID, "Fallback prompt expired")
		return
	}

	if action == "cancel" {
		s.sessionMgr.ClearPendingQuota(entryID)
		_ = s.client.AnswerCallbackQuery(ctx, cb.ID, "Cancelled")
		if cb.Message != nil && cb.Message.Chat != nil {
			_ = s.client.EditMessageText(ctx, cb.Message.Chat.ID, cb.Message.MessageID, "❎ <b>Model fallback cancelled.</b>")
		}
		return
	}

	if action == "pick" && len(parts) >= 4 {
		idx, err := strconv.Atoi(parts[3])
		if err != nil || idx < 0 || idx >= len(entry.Models) {
			_ = s.client.AnswerCallbackQuery(ctx, cb.ID, "Invalid model choice")
			return
		}
		chosenModel := entry.Models[idx]
		if err := s.gw.UpdateAgentModel(entry.TargetAgent, chosenModel); err != nil {
			_ = s.client.AnswerCallbackQuery(ctx, cb.ID, "Switch failed")
			if cb.Message != nil && cb.Message.Chat != nil {
				_ = s.client.EditMessageText(ctx, cb.Message.Chat.ID, cb.Message.MessageID,
					fmt.Sprintf("❌ <b>Model switch failed:</b> %s", html.EscapeString(err.Error())))
			}
			return
		}
		s.sessionMgr.ClearPendingQuota(entryID)
		_ = s.client.AnswerCallbackQuery(ctx, cb.ID, "Switched to "+chosenModel)
		if cb.Message != nil && cb.Message.Chat != nil {
			_ = s.client.EditMessageText(ctx, cb.Message.Chat.ID, cb.Message.MessageID,
				fmt.Sprintf("✔ Switched <code>@%s</code> to <code>%s</code>. Retrying your prompt...",
					html.EscapeString(entry.TargetAgent), html.EscapeString(chosenModel)))
		}
		turnCtx := WithMessageThreadID(s.serviceContext(), entry.ThreadID)
		s.startTurnAsync(turnCtx, entry.ChatID, cb.From.ID, entry.ThreadID, entry.SessionID, entry.Prompt)
	}
}

func (s *BotService) loadFallbackModels() []string {
	defaults := []string{
		"google:gemini-3.5-flash-lite",
		"google:gemini-2.5-flash",
		"google:gemini-2.5-pro",
		"google:gemini-2.5-flash-lite",
	}

	cfgDir := s.configDir
	if cfgDir == "" {
		cfgDir = "config"
	}
	raw, err := os.ReadFile(filepath.Join(cfgDir, "system.json"))
	if err != nil {
		return defaults
	}
	var parsed struct {
		Models struct {
			FallbackModels []string `json:"fallback_models"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Models.FallbackModels) == 0 {
		return defaults
	}
	return parsed.Models.FallbackModels
}

func (s *BotService) handleAutonomousTurn(req gateway.InboundTurnRequest, eventCh <-chan gateway.OutboundEvent) {
	chatID, threadID, found := s.sessionMgr.GetChatForSession(req.SessionID)
	if !found {
		chatID, threadID, found = s.sessionMgr.LastActiveChat()
	}
	if !found || chatID == 0 {
		for range eventCh {
		}
		return
	}

	ctx := WithMessageThreadID(s.serviceContext(), threadID)

	header := "📬 <b>Autonomous Background Alert</b>"
	if from := extractMailHeader(req.Prompt, "From: "); from != "" {
		header += fmt.Sprintf("\n• <b>From:</b> %s", html.EscapeString(from))
	}
	if subject := extractMailHeader(req.Prompt, "Subject: "); subject != "" {
		header += fmt.Sprintf("\n• <b>Subject:</b> %s", html.EscapeString(subject))
	}
	_, _ = s.client.SendMessage(ctx, chatID, header)

	runner := NewTurnRunner(
		s.gw,
		s.client,
		chatID,
		0,
		req.SessionID,
		req.Prompt,
		s.throttleInterval,
		s.sessionMgr,
		s.maxMessageLength,
	)
	runner.ConsumeEvents(ctx, eventCh)
}

func extractMailHeader(prompt, prefix string) string {
	for _, line := range strings.Split(prompt, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
		}
	}
	return ""
}

func truncateForTelegram(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}
