package telegram

import (
	"fmt"
	"regexp"
	"strings"

	"assistant/src/gateway"
)

var codeFenceRegex = regexp.MustCompile("^```(\\w*)")

// SplitMessage partitions markdown text into chunks under maxLen, preserving code block fences.
func SplitMessage(text string, maxLen int) []string {
	if text == "" {
		return []string{""}
	}
	if maxLen <= 0 {
		maxLen = DefaultMaxMessageLength
	}
	if len(text) <= maxLen {
		return []string{text}
	}

	var chunks []string
	lines := strings.Split(text, "\n")
	var currentChunk strings.Builder
	inCodeBlock := false
	codeBlockLang := ""

	for _, line := range lines {
		lineWithNewline := line + "\n"
		isFence, lang := extractCodeFence(line)

		if currentChunk.Len()+len(lineWithNewline) > maxLen {
			if currentChunk.Len() > 0 {
				chunkText := currentChunk.String()
				if inCodeBlock {
					chunkText += "```\n"
					chunks = append(chunks, strings.TrimSpace(chunkText))
					currentChunk.Reset()
					currentChunk.WriteString(fmt.Sprintf("```%s\n%s", codeBlockLang, lineWithNewline))
				} else {
					chunks = append(chunks, strings.TrimSpace(chunkText))
					currentChunk.Reset()
					currentChunk.WriteString(lineWithNewline)
				}
			} else {
				// Single line exceeds maxLen; slice directly
				for i := 0; i < len(line); i += maxLen {
					end := i + maxLen
					if end > len(line) {
						end = len(line)
					}
					chunks = append(chunks, line[i:end])
				}
			}
		} else {
			currentChunk.WriteString(lineWithNewline)
		}

		if isFence {
			inCodeBlock = !inCodeBlock
			if inCodeBlock {
				codeBlockLang = lang
			} else {
				codeBlockLang = ""
			}
		}
	}

	if currentChunk.Len() > 0 {
		tail := currentChunk.String()
		if inCodeBlock && !strings.HasSuffix(strings.TrimSpace(tail), "```") {
			tail += "\n```"
		}
		trimmed := strings.TrimSpace(tail)
		if trimmed != "" {
			chunks = append(chunks, trimmed)
		}
	}

	return chunks
}

func extractCodeFence(line string) (bool, string) {
	trimmed := strings.TrimSpace(line)
	matches := codeFenceRegex.FindStringSubmatch(trimmed)
	if len(matches) > 0 {
		lang := ""
		if len(matches) > 1 {
			lang = matches[1]
		}
		return true, lang
	}
	return false, ""
}

// FormatStatus renders a human-readable Telegram markdown status box.
func FormatStatus(phase gateway.ExecutionPhase, planSummary, activeWorker, activeSubtask, activeTool string) string {
	var sb strings.Builder
	sb.WriteString("🤖 *AI Assistant — Processing*\n")
	sb.WriteString(fmt.Sprintf("• *Phase:* `%s`\n", phase))

	if planSummary != "" {
		sb.WriteString(fmt.Sprintf("• *Plan:* %s\n", planSummary))
	}
	if activeWorker != "" {
		sb.WriteString(fmt.Sprintf("• *Active Worker:* `%s`\n", activeWorker))
	}
	if activeSubtask != "" {
		sb.WriteString(fmt.Sprintf("• *Task:* %s\n", activeSubtask))
	}
	if activeTool != "" {
		sb.WriteString(fmt.Sprintf("• *Tool in flight:* 🛠 `%s`\n", activeTool))
	}

	return sb.String()
}

// FormatStatusHTML renders a rich Telegram HTML status card with emoji badges and progress indicators.
func FormatStatusHTML(phase gateway.ExecutionPhase, planSummary, activeWorker, activeSubtask, activeTool string) string {
	return FormatStatusDetailHTML(phase, planSummary, activeWorker, activeSubtask, activeTool, "", "")
}

// FormatStatusDetailHTML renders a rich Telegram HTML status card including live status details and thinking progress.
func FormatStatusDetailHTML(phase gateway.ExecutionPhase, planSummary, activeWorker, activeSubtask, activeTool, statusDetail, thoughtPreview string) string {
	var sb strings.Builder
	sb.WriteString("🤖 <b>AI Assistant — Processing</b>\n")
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")

	phaseIcon := "🔄"
	switch phase {
	case gateway.PhaseExecuting:
		phaseIcon = "⚡"
	case gateway.PhaseWaitingApproval:
		phaseIcon = "⏸"
	case gateway.PhaseCompleted:
		phaseIcon = "✔"
	case gateway.PhaseFailed:
		phaseIcon = "✖"
	case gateway.PhaseIdle:
		phaseIcon = "💤"
	}

	sb.WriteString(fmt.Sprintf("• <b>Phase:</b> %s <code>%s</code>\n", phaseIcon, phase))

	if planSummary != "" {
		sb.WriteString(fmt.Sprintf("• <b>Plan:</b> %s\n", escapeTelegramHTML(planSummary)))
	}
	if activeWorker != "" {
		sb.WriteString(fmt.Sprintf("• <b>Active Worker:</b> <code>%s</code>\n", escapeTelegramHTML(activeWorker)))
	}
	if activeSubtask != "" {
		sb.WriteString(fmt.Sprintf("• <b>Task:</b> %s\n", escapeTelegramHTML(activeSubtask)))
	}
	if activeTool != "" {
		sb.WriteString(fmt.Sprintf("• <b>Tool in flight:</b> 🛠 <code>%s</code>\n", escapeTelegramHTML(activeTool)))
	}
	if statusDetail != "" {
		sb.WriteString(fmt.Sprintf("• <b>Status:</b> %s\n", escapeTelegramHTML(statusDetail)))
	}
	if thoughtPreview != "" {
		sb.WriteString(fmt.Sprintf("• <b>Thinking:</b> <i>%s</i>\n", escapeTelegramHTML(thoughtPreview)))
	}

	return sb.String()
}

// FormatHITLPrompt builds a high-visibility approval message with inline action buttons.
func FormatHITLPrompt(hitl *gateway.HITLApprovalPrompt) (string, *InlineKeyboardMarkup) {
	if hitl == nil {
		return "", nil
	}

	text := fmt.Sprintf("⚠️ *Approval Required*\n\nTool: `%s`\nReason: %s\n\n_Choose an option below or reply with Approve / Deny:_",
		hitl.ToolName, hitl.Reason)
	if hitl.RequiresSecret {
		text = fmt.Sprintf("⚠️ *Approval Required*\n\nTool: `%s`\nReason: %s\n\n🔒 _This command requires a local sudo password and cannot be elevated from Telegram unless sudo credentials are cached or NOPASSWD is configured._",
			hitl.ToolName, hitl.Reason)
	}

	markup := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "✅ Approve", CallbackData: fmt.Sprintf("hitl:approve:%s", hitl.RequestID)},
				{Text: "❌ Deny", CallbackData: fmt.Sprintf("hitl:deny:%s", hitl.RequestID)},
			},
		},
	}

	return text, markup
}

// FormatMetrics formats token consumption and execution duration into a footer line.
func FormatMetrics(metrics *gateway.TurnMetrics) string {
	if metrics == nil {
		return ""
	}
	return fmt.Sprintf("📊 _Duration: %dms | Tokens: in=%d, out=%d_",
		metrics.TotalDurationMs, metrics.PromptTokens, metrics.CompletionTokens)
}

// FormatMetricsHTML formats token consumption and execution duration into a valid Telegram HTML footer.
func FormatMetricsHTML(metrics *gateway.TurnMetrics) string {
	if metrics == nil {
		return ""
	}
	return fmt.Sprintf("📊 <i>Duration: %dms | Tokens: in=%d, out=%d</i>",
		metrics.TotalDurationMs, metrics.PromptTokens, metrics.CompletionTokens)
}

// FormatHelp returns command usage documentation.
func FormatHelp() string {
	return `🤖 <b>AI Assistant — Telegram Gateway Commands</b>
━━━━━━━━━━━━━━━━━━━━━━━━━━
<b>Chat &amp; Execution</b>
• Send any text (or <code>@agent &lt;prompt&gt;</code>) to run a turn.
• <code>/cancel</code> or <code>/stop</code> — Cancel the currently running turn.
• <code>/status</code> — Live execution state, active agent, model &amp; system vitals.
• <code>/approve [reason]</code> · <code>/deny [reason]</code> — Resolve pending HITL approval.

<b>Agents &amp; Models</b>
• <code>/switch [agent|auto]</code> — Sticky target an agent (or return to manager).
• <code>/agents</code> — List agents, status, models &amp; tools.
• <code>/agent enable|disable &lt;id&gt;</code> · <code>/agent model &lt;id&gt; &lt;model&gt;</code>
• <code>/models</code> — List available Google GenAI models.
• <code>/model set &lt;agent&gt; &lt;model&gt;</code> — Switch an agent's model.
• <code>/persona [name]</code> · <code>/personas</code> — View or switch active persona.
• <code>/voice [on|off|toggle|kokoro|piper]</code> — Toggle voice-note replies.
• <code>/curiosity [scope]</code> · <code>/audit [scope]</code> — Run PC &amp; profile audit.

<b>Sessions &amp; History</b>
• <code>/session</code> — Show active session ID, agent &amp; model.
• <code>/sessions</code> — List recent conversation sessions.
• <code>/resume [session_id]</code> — Resume latest or specific session.
• <code>/history [limit]</code> — Show recent messages in active session.
• <code>/rename &lt;title&gt;</code> · <code>/fork [msg_id]</code> — Rename or fork session.
• <code>/archive [session_id]</code> · <code>/delete &lt;session_id&gt;</code> — Archive or delete.
• <code>/checkpoint</code> — Save state &amp; inspect pending HITL checkpoints.
• <code>/reset</code> · <code>/clear</code> · <code>/new</code> — Start a fresh session.

<b>Files, Auth &amp; Server</b>
• <code>/getfile [--files] &lt;path...&gt;</code> — Send files, globs, or zipped folders.
• <code>/login [account] [force]</code> — Connect Google Workspace OAuth.
• <code>/daemons</code> · <code>/daemon start|stop|restart &lt;name&gt;</code> — Manage daemons.
• <code>/restart [quick|rebuild]</code> — Hot-reload or rebuild server.
• <code>/help</code> — Show this command reference.`
}

// FormatAccessDenied returns a security rejection message displaying the numeric ID.
func FormatAccessDenied(userID int64) string {
	return fmt.Sprintf("⛔ *Access Denied*\n\nYour Telegram User ID is: `%d`\nFor security, please add this ID to `TELEGRAM_ALLOWED_USER_IDS` in your configuration.", userID)
}
