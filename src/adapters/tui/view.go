package tui

import (
	"fmt"
	"strings"

	"assistant/src/adapters/markdown"
	"assistant/src/gateway/watchers/gmail"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

var (
	// Transparent-friendly palette aligned with cli/renderer.go
	colorBrand    = lipgloss.Color("#F59E0B") // Amber
	colorAccent   = lipgloss.Color("#38BDF8") // Sky Cyan
	colorIndigo   = lipgloss.Color("#818CF8") // Indigo
	colorEmerald  = lipgloss.Color("#34D399") // Emerald
	colorRose     = lipgloss.Color("#F87171") // Rose
	colorBorder   = lipgloss.Color("#475569") // Slate Border
	colorHairline = lipgloss.Color("#334155") // Subtle Rule
	colorMuted    = lipgloss.Color("#64748B") // Dim Slate
	colorDimText  = lipgloss.Color("#94A3B8") // Soft Slate
	colorText     = lipgloss.Color("#E2E8F0") // Crisp Light Text
	colorSelBg    = lipgloss.Color("#1E293B") // Subtle Selection Row

	styleBrand       = lipgloss.NewStyle().Bold(true).Foreground(colorBrand)
	styleAccent      = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	styleIndigo      = lipgloss.NewStyle().Bold(true).Foreground(colorIndigo)
	styleEmerald     = lipgloss.NewStyle().Bold(true).Foreground(colorEmerald)
	styleRose        = lipgloss.NewStyle().Bold(true).Foreground(colorRose)
	styleMuted       = lipgloss.NewStyle().Foreground(colorMuted)
	styleDimText     = lipgloss.NewStyle().Foreground(colorDimText)
	styleText        = lipgloss.NewStyle().Foreground(colorText)
	styleHairline    = lipgloss.NewStyle().Foreground(colorHairline)
	styleKeyCap      = lipgloss.NewStyle().Bold(true).Foreground(colorText)
	styleSuggestSel  = lipgloss.NewStyle().Bold(true).Foreground(colorAccent).Background(colorSelBg)
	styleSuggestNorm = lipgloss.NewStyle().Foreground(colorText)
	styleThoughtLog  = lipgloss.NewStyle().Italic(true).Foreground(colorMuted)
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// ViewResult contains the rendered ANSI string and 1-based hardware cursor coordinates.
type ViewResult struct {
	Screen    string
	CursorRow int
	CursorCol int
}

// RenderScreen generates the complete screen frame and returns the active cursor coordinates.
func RenderScreen(s *UIState) ViewResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.Width < 65 || s.Height < 18 {
		return ViewResult{
			Screen:    renderTerminalTooSmall(s.Width, s.Height),
			CursorRow: 1,
			CursorCol: 1,
		}
	}

	header := renderHeader(s) // 2 lines
	headerHeight := 2
	footer := renderFooter(s) // 1 line
	footerHeight := 1

	inputBox, inputHeight, relCursorRow, relCursorCol := renderInputBox(s)

	hitlStr := ""
	hitlHeight := 0
	if s.PendingHITL != nil {
		hitlStr = renderHITLCard(s)
		hitlHeight = lineCount(hitlStr)
	}

	suggestStr := ""
	suggestHeight := 0
	availAfterCore := s.Height - headerHeight - footerHeight - inputHeight - hitlHeight
	if s.IsSuggestVisible && len(s.Suggestions) > 0 && s.PendingHITL == nil && availAfterCore >= 10 {
		maxRows := minInt(6, availAfterCore-8)
		if maxRows >= 2 {
			suggestStr = renderSuggestions(s, maxRows)
			suggestHeight = lineCount(suggestStr)
		}
	}

	mainHeight := s.Height - headerHeight - footerHeight - inputHeight - hitlHeight - suggestHeight
	if mainHeight < 5 {
		mainHeight = 5
	}

	panes := renderMainPanes(s, mainHeight)

	var sections []string
	sections = append(sections, header, panes)
	if hitlStr != "" {
		sections = append(sections, hitlStr)
	}
	if suggestStr != "" {
		sections = append(sections, suggestStr)
	}
	sections = append(sections, inputBox, footer)

	rawLines := strings.Split(strings.Join(sections, "\n"), "\n")
	// Strict screen height & width clamp so terminal never scrolls or wraps.
	if len(rawLines) > s.Height {
		rawLines = rawLines[:s.Height]
	}
	for len(rawLines) < s.Height {
		rawLines = append(rawLines, "")
	}
	for i, l := range rawLines {
		if ansi.StringWidth(l) > s.Width {
			rawLines[i] = ansi.Truncate(l, s.Width, "")
		}
	}

	cursorRow := headerHeight + mainHeight + hitlHeight + suggestHeight + relCursorRow
	if cursorRow < 1 {
		cursorRow = 1
	}
	if cursorRow > s.Height {
		cursorRow = s.Height
	}
	cursorCol := relCursorCol
	if cursorCol < 1 {
		cursorCol = 1
	}
	if cursorCol > s.Width {
		cursorCol = s.Width
	}

	return ViewResult{
		Screen:    strings.Join(rawLines, "\n"),
		CursorRow: cursorRow,
		CursorCol: cursorCol,
	}
}

func renderHeader(s *UIState) string {
	sessShort := s.SessionID
	if len(sessShort) > 8 {
		sessShort = sessShort[:8]
	}
	agentName := s.ActiveAgent
	if agentName == "" {
		agentName = "manager"
	}
	modelName := s.AssignedModel
	if modelName == "" {
		modelName = "auto"
	}

	var statusBadge string
	switch {
	case s.PendingHITL != nil:
		statusBadge = styleBrand.Render("⚠ Approval")
	case s.IsGenerating:
		frame := spinnerFrames[s.SpinnerTick%len(spinnerFrames)]
		label := "Streaming"
		if s.StatusMessage != "" && len(s.StatusMessage) <= 22 {
			label = s.StatusMessage
		}
		statusBadge = styleAccent.Render(frame + " " + label)
	default:
		statusBadge = styleEmerald.Render("● Ready")
	}

	logsTag := styleMuted.Render("Logs:Off")
	if s.ShowMailsPane {
		logsTag = styleAccent.Render(fmt.Sprintf("Mails:%d", len(s.MailItems)))
	} else if s.ShowLogsPane && s.Width >= 100 {
		logsTag = styleDimText.Render("Logs:On")
	}

	right := statusBadge + styleMuted.Render(" │ ") + logsTag + " "
	rightW := ansi.StringWidth(right)

	leftMax := s.Width - rightW - 2
	if leftMax < 20 {
		leftMax = 20
	}

	sep := styleMuted.Render(" · ")
	left := " " + styleBrand.Render("◆ Assistant TUI") +
		sep + styleMuted.Render(sessShort) +
		sep + styleAgentBadge(agentName) +
		sep + styleDimText.Render(modelName)

	if ansi.StringWidth(left) > leftMax {
		left = ansi.Truncate(left, leftMax, "…")
	}

	pad := s.Width - ansi.StringWidth(left) - rightW
	if pad < 1 {
		pad = 1
	}
	topLine := left + strings.Repeat(" ", pad) + right
	if ansi.StringWidth(topLine) > s.Width {
		topLine = ansi.Truncate(topLine, s.Width, "")
	}
	ruleLine := styleHairline.Render(strings.Repeat("─", s.Width))
	return topLine + "\n" + ruleLine
}

func renderFooter(s *UIState) string {
	type hint struct {
		key  string
		desc string
	}
	var items []hint
	switch {
	case s.PendingHITL != nil && s.PendingHITL.RequiresSecret:
		items = []hint{
			{"Enter", "submit"},
			{"Esc", "deny"},
			{"Ctrl+L", "logs"},
			{"Ctrl+C", "cancel"},
		}
	case s.PendingHITL != nil:
		items = []hint{
			{"y", "approve"},
			{"n", "deny"},
			{"Ctrl+L", "logs"},
			{"Ctrl+C", "cancel"},
		}
	case s.ShowMailsPane:
		items = []hint{
			{"↑/↓", "select"},
			{"PgUp/Dn", "scroll"},
			{"/mails", "refresh"},
			{"Ctrl+E/Esc", "close"},
			{"Ctrl+C", "cancel/quit"},
		}
	default:
		items = []hint{
			{"Tab", "complete"},
			{"Enter", "send"},
			{"Ctrl+E", "mails"},
			{"Ctrl+L", "logs"},
			{"Ctrl+T", "focus"},
			{"PgUp/Dn", "scroll"},
			{"Ctrl+C", "cancel/quit"},
			{"/help", "commands"},
		}
	}

	var parts []string
	for _, it := range items {
		parts = append(parts, styleKeyCap.Render(it.key)+" "+styleMuted.Render(it.desc))
	}
	line := " " + strings.Join(parts, styleHairline.Render(" · "))
	if ansi.StringWidth(line) > s.Width {
		line = ansi.Truncate(line, s.Width, "…")
	}
	return line
}

func renderMainPanes(s *UIState, height int) string {
	if s.ShowMailsPane {
		return renderMailPanes(s, height)
	}

	innerHeight := height - 2
	if innerHeight < 1 {
		innerHeight = 1
	}

	if !s.ShowLogsPane || s.Width < 100 {
		respBoxWidth := s.Width
		textWidth := respBoxWidth - 4
		lines := prepareResponseLines(s, textWidth)
		sliced, maxScroll := sliceLinesClamped(lines, innerHeight, &s.ResponseScroll)
		s.MaxResponseScroll = maxScroll

		badge := scrollBadge(s.ResponseScroll)
		return buildBorderedPane("Conversation", badge, sliced, respBoxWidth, height, colorAccent)
	}

	respBoxWidth := (s.Width * 64) / 100
	logsBoxWidth := s.Width - respBoxWidth - 1

	respTextWidth := respBoxWidth - 4
	logsTextWidth := logsBoxWidth - 4

	respLines := prepareResponseLines(s, respTextWidth)
	respSliced, maxRespScroll := sliceLinesClamped(respLines, innerHeight, &s.ResponseScroll)
	s.MaxResponseScroll = maxRespScroll

	logsLines := prepareLogLines(s.Logs, logsTextWidth)
	logsSliced, maxLogsScroll := sliceLinesClamped(logsLines, innerHeight, &s.LogsScroll)
	s.MaxLogsScroll = maxLogsScroll

	respBorderColor := colorBorder
	logsBorderColor := colorBorder
	if s.Focus == FocusLogs {
		logsBorderColor = colorIndigo
	} else {
		respBorderColor = colorAccent
	}

	left := buildBorderedPane("Conversation", scrollBadge(s.ResponseScroll), respSliced, respBoxWidth, height, respBorderColor)
	right := buildBorderedPane("Telemetry & Logs", scrollBadge(s.LogsScroll), logsSliced, logsBoxWidth, height, logsBorderColor)

	leftRows := strings.Split(left, "\n")
	rightRows := strings.Split(right, "\n")
	return joinHorizontalPanes(leftRows, rightRows, height)
}

func joinHorizontalPanes(leftRows, rightRows []string, height int) string {
	var joined strings.Builder
	for i := 0; i < height; i++ {
		var l, r string
		if i < len(leftRows) {
			l = leftRows[i]
		}
		if i < len(rightRows) {
			r = rightRows[i]
		}
		joined.WriteString(l)
		joined.WriteByte(' ')
		joined.WriteString(r)
		if i < height-1 {
			joined.WriteByte('\n')
		}
	}
	return joined.String()
}

func renderMailPanes(s *UIState, height int) string {
	innerHeight := height - 2
	if innerHeight < 1 {
		innerHeight = 1
	}

	title := fmt.Sprintf("Intercepted Mails (%d)", len(s.MailItems))

	if s.Width < 100 {
		textWidth := s.Width - 4
		lines := prepareMailListLines(s.MailItems, s.SelectedMail, textWidth, innerHeight)
		if len(s.MailItems) > 0 && s.SelectedMail >= 0 && s.SelectedMail < len(s.MailItems) {
			lines = append(lines, styleHairline.Render(strings.Repeat("─", minInt(textWidth, 32))))
			lines = append(lines, prepareMailDetailLines(s.MailItems[s.SelectedMail], textWidth)...)
		}
		sliced, maxScroll := sliceLinesClamped(lines, innerHeight, &s.MailDetailScroll)
		s.MaxMailDetailScroll = maxScroll
		return buildBorderedPane(title, scrollBadge(s.MailDetailScroll), sliced, s.Width, height, colorAccent)
	}

	listBoxWidth := (s.Width * 42) / 100
	detailBoxWidth := s.Width - listBoxWidth - 1
	listTextWidth := listBoxWidth - 4
	detailTextWidth := detailBoxWidth - 4

	listLines := prepareMailListLines(s.MailItems, s.SelectedMail, listTextWidth, innerHeight)
	var detailLines []string
	if len(s.MailItems) > 0 && s.SelectedMail >= 0 && s.SelectedMail < len(s.MailItems) {
		detailLines = prepareMailDetailLines(s.MailItems[s.SelectedMail], detailTextWidth)
	} else {
		detailLines = []string{
			styleMuted.Render("Select an intercepted email to inspect its headers and content."),
		}
	}

	detailSliced, maxDetailScroll := sliceLinesClamped(detailLines, innerHeight, &s.MailDetailScroll)
	s.MaxMailDetailScroll = maxDetailScroll

	left := buildBorderedPane(title, "", listLines, listBoxWidth, height, colorAccent)
	right := buildBorderedPane("Mail Details", scrollBadge(s.MailDetailScroll), detailSliced, detailBoxWidth, height, colorIndigo)
	return joinHorizontalPanes(strings.Split(left, "\n"), strings.Split(right, "\n"), height)
}

func prepareMailListLines(items []gmail.InterceptedEmail, selected, width, innerHeight int) []string {
	if width < 10 {
		width = 10
	}
	if len(items) == 0 {
		return []string{
			styleDimText.Render("No emails intercepted yet by the Gmail watcher daemon."),
			"",
			styleMuted.Render("Tip: Ensure gmail_watcher.json is enabled and authenticated."),
			styleMuted.Render("Press Esc or Ctrl+E to return to conversation."),
		}
	}

	// Keep the selected item visible within the viewport window.
	start := 0
	if selected >= innerHeight {
		start = selected - innerHeight + 1
	}
	if start < 0 {
		start = 0
	}

	lines := make([]string, 0, len(items)-start)
	for i := start; i < len(items); i++ {
		item := items[i]
		ts := item.InterceptedAt
		if ts.IsZero() {
			ts = item.Date
		}
		timeStr := ts.Local().Format("15:04")

		badge := "[EXT]"
		if item.SelfMail {
			badge = "[SELF]"
		}

		subj := strings.TrimSpace(item.Subject)
		if subj == "" {
			subj = "(No Subject)"
		}
		from := strings.TrimSpace(item.From)
		if from == "" {
			from = "unknown"
		}

		prefix := "  "
		if i == selected {
			prefix = "▶ "
		}

		row := fmt.Sprintf("%s%s %s %s — %s", prefix, timeStr, badge, from, subj)
		if ansi.StringWidth(row) > width {
			row = ansi.Truncate(row, width, "…")
		}
		if i == selected {
			lines = append(lines, styleSuggestSel.Width(width).Render(row))
		} else if item.SelfMail {
			lines = append(lines, styleEmerald.Render(row))
		} else {
			lines = append(lines, styleText.Render(row))
		}
	}
	return lines
}

func prepareMailDetailLines(item gmail.InterceptedEmail, width int) []string {
	if width < 10 {
		width = 10
	}

	var lines []string
	addField := func(label, value string, valStyle lipgloss.Style) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		prefix := label + ": "
		avail := width - ansi.StringWidth(prefix)
		if avail < 8 {
			avail = 8
		}
		wrapped := wrapRunes([]rune(value), avail)
		for idx, wline := range wrapped {
			if idx == 0 {
				lines = append(lines, styleMuted.Render(prefix)+valStyle.Render(wline))
			} else {
				lines = append(lines, strings.Repeat(" ", ansi.StringWidth(prefix))+valStyle.Render(wline))
			}
		}
	}

	kindLabel := "External (Triage)"
	kindStyle := styleAccent
	if item.SelfMail {
		kindLabel = "Self-Mail (Autonomous)"
		kindStyle = styleEmerald
	}

	acct := strings.TrimSpace(item.Account)
	if item.Alias != "" && !strings.EqualFold(item.Alias, acct) {
		if acct != "" {
			acct = fmt.Sprintf("%s (%s)", acct, item.Alias)
		} else {
			acct = item.Alias
		}
	}

	addField("Account", acct, styleBrand)
	addField("Type", kindLabel, kindStyle)
	addField("From", item.From, styleText)
	addField("To", item.To, styleDimText)
	addField("Subject", item.Subject, styleText)
	if !item.Date.IsZero() {
		addField("Sent", item.Date.Local().Format("2006-01-02 15:04:05"), styleDimText)
	}
	if !item.InterceptedAt.IsZero() {
		addField("Intercepted", item.InterceptedAt.Local().Format("2006-01-02 15:04:05"), styleDimText)
	}
	addField("Message-ID", item.ID, styleMuted)
	addField("Thread-ID", item.ThreadID, styleMuted)

	lines = append(lines, styleHairline.Render(strings.Repeat("─", minInt(width, 48))))

	body := strings.TrimSpace(item.Body)
	if body == "" {
		body = strings.TrimSpace(item.Snippet)
	}
	if body == "" {
		lines = append(lines, styleMuted.Render("(No body or snippet available)"))
		return lines
	}

	for _, rawPara := range strings.Split(body, "\n") {
		if strings.TrimSpace(rawPara) == "" {
			lines = append(lines, "")
			continue
		}
		for _, wline := range wrapRunes([]rune(rawPara), width) {
			lines = append(lines, styleText.Render(wline))
		}
	}
	return lines
}

func scrollBadge(scroll int) string {
	if scroll <= 0 {
		return ""
	}
	return fmt.Sprintf("↑ %d", scroll)
}

func buildBorderedPane(title, rightBadge string, contentLines []string, boxWidth, boxHeight int, borderColor lipgloss.Color) string {
	if boxWidth < 6 {
		boxWidth = 6
	}
	if boxHeight < 3 {
		boxHeight = 3
	}
	innerWidth := boxWidth - 4
	innerHeight := boxHeight - 2
	bStyle := lipgloss.NewStyle().Foreground(borderColor)
	tStyle := lipgloss.NewStyle().Bold(true).Foreground(borderColor)

	// Top border: ╭─ Title ───── [↑ N] ─╮
	leftTitle := bStyle.Render("╭─ ") + tStyle.Render(title) + bStyle.Render(" ")
	leftTitleW := ansi.StringWidth(leftTitle)

	rightPart := ""
	if rightBadge != "" {
		rightPart = bStyle.Render(" ") + styleBrand.Render("["+rightBadge+"]") + bStyle.Render(" ─╮")
	} else {
		rightPart = bStyle.Render("╮")
	}
	rightPartW := ansi.StringWidth(rightPart)

	fillDashes := boxWidth - leftTitleW - rightPartW
	if fillDashes < 1 {
		fillDashes = 1
	}
	topBorder := leftTitle + bStyle.Render(strings.Repeat("─", fillDashes)) + rightPart
	if ansi.StringWidth(topBorder) > boxWidth {
		topBorder = ansi.Truncate(topBorder, boxWidth, "")
	}

	var sb strings.Builder
	sb.WriteString(topBorder)
	sb.WriteByte('\n')

	for i := 0; i < innerHeight; i++ {
		var line string
		if i < len(contentLines) {
			line = contentLines[i]
		}
		if ansi.StringWidth(line) > innerWidth {
			line = ansi.Truncate(line, innerWidth, "…")
		}
		pad := innerWidth - ansi.StringWidth(line)
		if pad < 0 {
			pad = 0
		}
		sb.WriteString(bStyle.Render("│ "))
		sb.WriteString(line)
		if pad > 0 {
			sb.WriteString(strings.Repeat(" ", pad))
		}
		sb.WriteString(bStyle.Render(" │"))
		sb.WriteByte('\n')
	}

	bottomBorder := bStyle.Render("╰" + strings.Repeat("─", boxWidth-2) + "╯")
	sb.WriteString(bottomBorder)
	return sb.String()
}

func renderConversationMessageLines(msg ConversationMessage, width int) []string {
	var msgLines []string
	switch msg.Role {
	case RoleUser:
		msgLines = append(msgLines, styleEmerald.Render("› You"))
		wrapped := markdown.WrapANSI(styleText.Render(msg.Content), width)
		msgLines = append(msgLines, strings.Split(wrapped, "\n")...)

	case RoleAssistant:
		label := "◆ Assistant"
		if msg.Agent != "" && msg.Agent != "manager" {
			label = "◆ @" + msg.Agent
		}
		msgLines = append(msgLines, styleAccent.Render(label))
		rendered := markdown.Render(msg.Content, markdown.Options{Width: width})
		if rendered != "" {
			msgLines = append(msgLines, strings.Split(rendered, "\n")...)
		}

	case RoleError:
		errLine := styleRose.Render("✖ Error: ") + msg.Content
		wrapped := markdown.WrapANSI(errLine, width)
		msgLines = append(msgLines, strings.Split(wrapped, "\n")...)

	default: // RoleSystem
		rendered := markdown.Render(msg.Content, markdown.Options{Width: width})
		if rendered != "" {
			msgLines = append(msgLines, strings.Split(rendered, "\n")...)
		}
	}
	return msgLines
}

func prepareResponseLines(s *UIState, width int) []string {
	if width < 16 {
		width = 16
	}

	var lines []string
	if len(s.Messages) > 0 {
		for i := range s.Messages {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			if s.Messages[i].cachedWidth != width || s.Messages[i].cachedLines == nil {
				s.Messages[i].cachedLines = renderConversationMessageLines(s.Messages[i], width)
				s.Messages[i].cachedWidth = width
			}
			lines = append(lines, s.Messages[i].cachedLines...)
		}
	} else {
		for _, l := range s.ConversationLines {
			var rendered string
			if strings.HasPrefix(l, "User: ") {
				rendered = markdown.WrapANSI(styleEmerald.Render("› You: ")+l[6:], width)
			} else if strings.HasPrefix(l, "Assistant: ") {
				rendered = markdown.WrapANSI(styleAccent.Render("◆ Assistant: ")+markdown.Render(l[11:], markdown.Options{Width: width}), width)
			} else {
				rendered = markdown.Render(l, markdown.Options{Width: width})
			}
			lines = append(lines, strings.Split(rendered, "\n")...)
		}
	}

	active := s.ActiveResponse.String()
	if active != "" {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		frame := spinnerFrames[s.SpinnerTick%len(spinnerFrames)]
		lines = append(lines, styleAccent.Render("◆ Assistant ")+styleMuted.Render(frame))
		rendered := markdown.Render(active, markdown.Options{Width: width, Streaming: true})
		if rendered != "" {
			lines = append(lines, strings.Split(rendered, "\n")...)
		}
	} else if s.IsGenerating {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		frame := spinnerFrames[s.SpinnerTick%len(spinnerFrames)]
		status := "Thinking..."
		if s.StatusMessage != "" {
			status = s.StatusMessage
		}
		lines = append(lines, styleAccent.Render(frame+" ")+styleDimText.Render(status))
	}

	if len(lines) == 0 {
		lines = append(lines, styleMuted.Render("Awaiting input... Type a prompt, `/` for commands, or `@` for agents."))
	}
	return lines
}

func renderLogEntryLines(e LogEntry, width int) []string {
	var entryLines []string
	ts := styleMuted.Render(e.Timestamp.Format("15:04:05"))
	catTag := formatLogCategory(e.Category, e.IsError)
	prefix := ts + " " + catTag + " "
	prefixW := ansi.StringWidth(prefix)
	msgText := ansi.Strip(strings.Join(strings.Fields(e.Message), " "))

	firstW := width - prefixW
	if firstW < 10 {
		// Narrow pane: put header on one line and wrap message below
		entryLines = append(entryLines, ansi.Truncate(prefix, width, "…"))
		wrapped := strings.Split(ansi.Wrap(msgText, width-2, ""), "\n")
		for _, wl := range wrapped {
			if e.Category == "THOUGHT" {
				wl = styleThoughtLog.Render(wl)
			}
			entryLines = append(entryLines, "  "+wl)
		}
		return entryLines
	}

	// Wrap message: first chunk fits beside prefix, remaining chunks indent cleanly
	firstLine := ansi.Truncate(msgText, firstW, "")
	rest := strings.TrimSpace(strings.TrimPrefix(msgText, firstLine))
	if e.Category == "THOUGHT" {
		entryLines = append(entryLines, prefix+styleThoughtLog.Render(firstLine))
	} else {
		entryLines = append(entryLines, prefix+firstLine)
	}
	if rest != "" {
		contW := width - 2
		if contW < 8 {
			contW = 8
		}
		wrapped := strings.Split(ansi.Wrap(rest, contW, ""), "\n")
		for _, wl := range wrapped {
			if e.Category == "THOUGHT" {
				wl = styleThoughtLog.Render(wl)
			}
			entryLines = append(entryLines, "  "+wl)
		}
	}
	return entryLines
}

func prepareLogLines(entries []LogEntry, width int) []string {
	if width < 16 {
		width = 16
	}
	if len(entries) == 0 {
		return []string{styleMuted.Render("No telemetry events yet.")}
	}
	var lines []string
	for i := range entries {
		if entries[i].cachedWidth != width || entries[i].cachedLines == nil {
			entries[i].cachedLines = renderLogEntryLines(entries[i], width)
			entries[i].cachedWidth = width
		}
		lines = append(lines, entries[i].cachedLines...)
	}
	return lines
}

func formatLogCategory(category string, isError bool) string {
	if isError {
		return styleRose.Render("[" + category + "]")
	}
	switch category {
	case "THOUGHT":
		return styleMuted.Render("[THOUGHT]")
	case "TOOL-CALL":
		return styleAccent.Render("[TOOL]")
	case "TOOL-OK", "SUBTASK-OK":
		return styleEmerald.Render("[" + category + "]")
	case "PHASE", "PLAN":
		return styleIndigo.Render("[" + category + "]")
	case "APPROVAL":
		return styleBrand.Render("[APPROVAL]")
	default:
		return styleBrand.Render("[" + category + "]")
	}
}

func sliceLinesClamped(lines []string, height int, scroll *int) ([]string, int) {
	if height <= 0 || len(lines) == 0 {
		if scroll != nil {
			*scroll = 0
		}
		return nil, 0
	}
	total := len(lines)
	maxScroll := total - height
	if maxScroll < 0 {
		maxScroll = 0
	}
	curScroll := 0
	if scroll != nil {
		if *scroll > maxScroll {
			*scroll = maxScroll
		}
		if *scroll < 0 {
			*scroll = 0
		}
		curScroll = *scroll
	}

	end := total - curScroll
	if end > total {
		end = total
	}
	if end < 1 {
		end = 1
	}
	start := end - height
	if start < 0 {
		start = 0
	}
	return lines[start:end], maxScroll
}

func renderHITLCard(s *UIState) string {
	p := s.PendingHITL
	if p == nil {
		return ""
	}
	innerW := s.Width - 4
	if innerW < 20 {
		innerW = 20
	}

	var rows []string
	rows = append(rows, styleBrand.Render("Tool: ")+styleText.Render(p.ToolName))
	if p.Reason != "" {
		rows = append(rows, styleDimText.Render("Reason: "+ansi.Truncate(p.Reason, innerW-8, "…")))
	}
	if strings.TrimSpace(p.ArgumentsJSON) != "" {
		argsOneLine := strings.ReplaceAll(p.ArgumentsJSON, "\n", " ")
		rows = append(rows, styleMuted.Render("Args: "+ansi.Truncate(argsOneLine, innerW-6, "…")))
	}
	if p.RequiresSecret {
		rows = append(rows, styleEmerald.Render("🔒 Enter sudo password below (masked)   [Enter] Approve & Run")+"   "+styleRose.Render("[Esc] Deny"))
	} else {
		rows = append(rows, styleEmerald.Render("[y] Approve & Run")+"   "+styleRose.Render("[n] Deny"))
	}

	return buildBorderedPane("⚠ Approval Required", "", rows, s.Width, len(rows)+2, colorBrand)
}

func renderSuggestions(s *UIState, maxShow int) string {
	total := len(s.Suggestions)
	if total == 0 || maxShow <= 0 {
		return ""
	}
	if maxShow > total {
		maxShow = total
	}

	// Sliding window around SelectedSuggest
	start := 0
	if s.SelectedSuggest >= maxShow {
		start = s.SelectedSuggest - maxShow + 1
	}
	end := start + maxShow
	if end > total {
		end = total
		start = end - maxShow
		if start < 0 {
			start = 0
		}
	}

	innerW := s.Width - 4
	var rows []string
	for i := start; i < end; i++ {
		item := s.Suggestions[i]
		descMax := innerW - 18
		if descMax < 8 {
			descMax = 8
		}
		desc := ansi.Truncate(item.Description, descMax, "…")
		line := fmt.Sprintf("%-13s %s", item.Token, desc)
		if i == s.SelectedSuggest {
			padded := "▸ " + line
			if ansi.StringWidth(padded) < innerW {
				padded += strings.Repeat(" ", innerW-ansi.StringWidth(padded))
			} else {
				padded = ansi.Truncate(padded, innerW, "…")
			}
			rows = append(rows, styleSuggestSel.Render(padded))
		} else {
			rows = append(rows, styleSuggestNorm.Render("  "+ansi.Truncate(line, innerW-2, "…")))
		}
	}

	badge := ""
	if total > maxShow {
		badge = fmt.Sprintf("%d/%d", s.SelectedSuggest+1, total)
	}
	return buildBorderedPane("Suggestions (Tab complete · Enter run)", badge, rows, s.Width, len(rows)+2, colorIndigo)
}

func renderInputBox(s *UIState) (boxStr string, height int, relRow int, relCol int) {
	promptPrefix := "› "
	prefixWidth := 2 // runewidth("› ") == 2
	innerW := s.Width - 4
	if innerW < 16 {
		innerW = 16
	}
	textCols := innerW - prefixWidth
	if textCols < 10 {
		textCols = 10
	}

	displayRunes := s.InputBuffer
	isSecretInput := s.PendingHITL != nil && s.PendingHITL.RequiresSecret
	if isSecretInput && len(s.InputBuffer) > 0 {
		displayRunes = make([]rune, len(s.InputBuffer))
		for i := range displayRunes {
			displayRunes[i] = '•'
		}
	}

	allLines := wrapRunes(displayRunes, textCols)
	if len(allLines) == 0 {
		allLines = []string{""}
	}
	cursorLine, cursorCol := computeCursorOffset(displayRunes, s.CursorPos, textCols)

	// Cap visible composer lines to 5 so main pane remains spacious.
	const maxVisible = 5
	startLine := 0
	if len(allLines) > maxVisible {
		if cursorLine >= maxVisible {
			startLine = cursorLine - maxVisible + 1
		}
		if startLine+maxVisible > len(allLines) {
			startLine = len(allLines) - maxVisible
		}
	}
	endLine := minInt(len(allLines), startLine+maxVisible)
	visible := allLines[startLine:endLine]

	var formatted []string
	for i, l := range visible {
		absIdx := startLine + i
		if absIdx == 0 {
			formatted = append(formatted, styleAccent.Render(promptPrefix)+l)
		} else {
			formatted = append(formatted, "  "+l)
		}
	}

	title := "Prompt"
	switch {
	case s.PendingHITL != nil && s.PendingHITL.RequiresSecret:
		title = "Sudo Password [Enter submit · Esc deny]"
	case s.PendingHITL != nil:
		title = "Approval Pending [y/n]"
	case s.ActiveAgent != "" && s.ActiveAgent != "manager" && s.ActiveAgent != "auto":
		title = "Prompt (@" + s.ActiveAgent + ")"
	}

	borderColor := colorBorder
	if s.PendingHITL != nil {
		borderColor = colorBrand
	} else if !s.IsGenerating {
		borderColor = colorAccent
	}

	box := buildBorderedPane(title, "", formatted, s.Width, len(formatted)+2, borderColor)

	// 1-indexed relative row inside box: row 1 = top border, row 2 = first content line
	relRow = 2 + (cursorLine - startLine)
	// 1-indexed col: "│ " (2 cols) + "› " (2 cols) + cursorCol + 1
	relCol = 5 + cursorCol

	return box, len(formatted) + 2, relRow, relCol
}

func styleAgentBadge(agent string) string {
	var col lipgloss.Color
	switch strings.ToLower(agent) {
	case "manager":
		col = colorBrand
	case "browser":
		col = colorEmerald
	case "research":
		col = colorIndigo
	case "curiosity":
		col = lipgloss.Color("#14B8A6")
	case "memory":
		col = lipgloss.Color("#EC4899")
	case "productivity":
		col = lipgloss.Color("#F472B6")
	default:
		col = colorAccent
	}
	return lipgloss.NewStyle().Bold(true).Foreground(col).Render("@" + agent)
}

func wrapRunes(input []rune, maxCols int) []string {
	if len(input) == 0 {
		return []string{""}
	}
	if maxCols <= 0 {
		maxCols = 40
	}

	var lines []string
	var current strings.Builder
	curWidth := 0

	for _, r := range input {
		if r == '\n' {
			lines = append(lines, current.String())
			current.Reset()
			curWidth = 0
			continue
		}
		rw := runewidth.RuneWidth(r)
		if curWidth+rw > maxCols {
			lines = append(lines, current.String())
			current.Reset()
			curWidth = 0
		}
		current.WriteRune(r)
		curWidth += rw
	}
	lines = append(lines, current.String())
	return lines
}

func computeCursorOffset(input []rune, pos, maxCols int) (int, int) {
	if pos > len(input) {
		pos = len(input)
	}
	if pos < 0 {
		pos = 0
	}
	if maxCols <= 0 {
		maxCols = 40
	}

	line := 0
	col := 0
	for i := 0; i < pos; i++ {
		r := input[i]
		if r == '\n' {
			line++
			col = 0
			continue
		}
		rw := runewidth.RuneWidth(r)
		if col+rw > maxCols {
			line++
			col = 0
		}
		col += rw
	}
	return line, col
}

func renderTerminalTooSmall(w, h int) string {
	return fmt.Sprintf("Terminal resolution (%dx%d) is below the minimum required (65x18).\nPlease resize your terminal window.", w, h)
}

func lineCount(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
