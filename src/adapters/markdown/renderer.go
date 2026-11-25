package markdown

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	headingRegex     = regexp.MustCompile(`^\s{0,3}(#{1,6})\s+(.+?)\s*#*\s*$`)
	orderedListRegex = regexp.MustCompile(`^([ \t]*)(\d{1,4}[.)])\s+(.*)$`)
	bulletListRegex  = regexp.MustCompile(`^([ \t]*)([-*+])\s+(.*)$`)
	blockquoteRegex  = regexp.MustCompile(`^\s{0,3}((?:>\s*)+)(.*)$`)
)

// Options configures how Markdown is converted into terminal ANSI output.
type Options struct {
	// Width is the maximum visible column width for wrapped lines, tables, and rules.
	// A value <= 0 disables forced line wrapping while preserving table and rule formatting.
	Width int
	// Streaming indicates the input may be incomplete (e.g. an open code fence mid-stream).
	Streaming bool
}

// Render converts a complete or in-progress Markdown document into ANSI-styled terminal text.
func Render(input string, opts Options) string {
	normalized := normalizeNewlines(input)
	trimmed := strings.TrimRight(normalized, "\n")
	if strings.TrimSpace(trimmed) == "" {
		return ""
	}

	sp := NewStreamProcessor(opts)
	var out strings.Builder
	out.WriteString(sp.Write(trimmed))
	out.WriteString(sp.Flush())
	return strings.TrimRight(out.String(), "\n")
}

// RenderWidth is a convenience wrapper around Render with the specified column width.
func RenderWidth(input string, width int) string {
	return Render(input, Options{Width: width})
}

// WrapANSI wraps ANSI-styled text to maxWidth display columns without corrupting escape sequences.
func WrapANSI(text string, maxWidth int) string {
	if maxWidth <= 0 || text == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if ansi.StringWidth(line) > maxWidth {
			lines[i] = ansi.Wrap(line, maxWidth, "")
		}
	}
	return strings.Join(lines, "\n")
}

// StreamProcessor incrementally converts streaming Markdown chunks into ANSI-styled terminal output.
type StreamProcessor struct {
	opts               Options
	partial            strings.Builder
	inCodeBlock        bool
	fenceMarker        byte
	fenceLen           int
	inThoughtBlock     bool
	thoughtCloseTag    string
	pendingTableHeader string
	tableLines         []string
}

// NewStreamProcessor creates an initialized incremental Markdown processor.
func NewStreamProcessor(opts Options) *StreamProcessor {
	return &StreamProcessor{opts: opts}
}

// SetWidth updates the target terminal width for subsequent output.
func (sp *StreamProcessor) SetWidth(width int) {
	sp.opts.Width = width
}

// Reset clears all buffered streaming state for reuse across turns.
func (sp *StreamProcessor) Reset() {
	sp.partial.Reset()
	sp.inCodeBlock = false
	sp.fenceMarker = 0
	sp.fenceLen = 0
	sp.inThoughtBlock = false
	sp.thoughtCloseTag = ""
	sp.pendingTableHeader = ""
	sp.tableLines = nil
}

// HasPending reports whether there is un-flushed buffered text or an open block.
func (sp *StreamProcessor) HasPending() bool {
	return sp.partial.Len() > 0 || sp.inCodeBlock || sp.inThoughtBlock || sp.pendingTableHeader != "" || len(sp.tableLines) > 0
}

// Write ingests a streaming text delta and returns all newly finalized ANSI-rendered output.
func (sp *StreamProcessor) Write(chunk string) string {
	if chunk == "" {
		return ""
	}
	sp.partial.WriteString(normalizeNewlines(chunk))

	var out strings.Builder
	for {
		buf := sp.partial.String()
		idx := strings.IndexByte(buf, '\n')
		if idx < 0 {
			break
		}
		line := buf[:idx]
		rem := buf[idx+1:]
		sp.partial.Reset()
		sp.partial.WriteString(rem)

		sp.processLine(line, &out)
	}
	return out.String()
}

// Preview returns an ANSI-rendered preview of the currently buffered incomplete line
// for TTY live updates, without mutating processor state.
func (sp *StreamProcessor) Preview() string {
	if len(sp.tableLines) > 0 {
		return lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("#64748B")).Render("⋯ formatting table...")
	}
	part := sp.partial.String()
	if part == "" {
		return ""
	}
	if sp.inCodeBlock {
		return renderCodeLine(part, sp.opts.Width)
	}
	if sp.inThoughtBlock {
		return renderThoughtLine(part, sp.opts.Width)
	}
	// If the partial line could be a table row, render as normal preview until confirmed.
	var tmp strings.Builder
	sp.renderNormalLine(part, &tmp)
	return strings.TrimRight(tmp.String(), "\n")
}

// Flush closes any open blocks and renders all remaining buffered text.
func (sp *StreamProcessor) Flush() string {
	var out strings.Builder

	if sp.partial.Len() > 0 {
		rem := sp.partial.String()
		sp.partial.Reset()
		sp.processLine(rem, &out)
	}
	if len(sp.tableLines) > 0 {
		out.WriteString(renderTable(sp.tableLines, sp.opts.Width))
		out.WriteByte('\n')
		sp.tableLines = nil
	}
	if sp.pendingTableHeader != "" {
		sp.renderNormalLine(sp.pendingTableHeader, &out)
		sp.pendingTableHeader = ""
	}
	if sp.inCodeBlock {
		out.WriteString(renderCodeFooter(sp.opts.Width))
		out.WriteByte('\n')
		sp.inCodeBlock = false
	}
	sp.inThoughtBlock = false
	sp.thoughtCloseTag = ""

	return out.String()
}

func (sp *StreamProcessor) processLine(line string, out *strings.Builder) {
	// 1. Inside fenced code block
	if sp.inCodeBlock {
		if isFenceClose(line, sp.fenceMarker, sp.fenceLen) {
			out.WriteString(renderCodeFooter(sp.opts.Width))
			out.WriteByte('\n')
			sp.inCodeBlock = false
			sp.fenceMarker = 0
			sp.fenceLen = 0
			return
		}
		out.WriteString(renderCodeLine(line, sp.opts.Width))
		out.WriteByte('\n')
		return
	}

	// 2. Inside <thought>/<think>/<reasoning>/<reflection> block
	if sp.inThoughtBlock {
		trimmedLower := strings.ToLower(strings.TrimSpace(line))
		if trimmedLower == sp.thoughtCloseTag {
			sp.inThoughtBlock = false
			sp.thoughtCloseTag = ""
			return
		}
		out.WriteString(renderThoughtLine(line, sp.opts.Width))
		out.WriteByte('\n')
		return
	}

	// 3. Inside confirmed Markdown table
	if len(sp.tableLines) > 0 {
		trimmed := strings.TrimSpace(line)
		if IsTableRow(trimmed) {
			sp.tableLines = append(sp.tableLines, trimmed)
			return
		}
		out.WriteString(renderTable(sp.tableLines, sp.opts.Width))
		out.WriteByte('\n')
		sp.tableLines = nil
	}

	// 4. Confirm or reject pending 1-line table header candidate
	if sp.pendingTableHeader != "" {
		trimmed := strings.TrimSpace(line)
		if IsTableSeparatorRow(trimmed) {
			sp.tableLines = []string{sp.pendingTableHeader, trimmed}
			sp.pendingTableHeader = ""
			return
		}
		sp.renderNormalLine(sp.pendingTableHeader, out)
		sp.pendingTableHeader = ""
	}

	// 5. Check for opening fenced code block
	if marker, length, lang, ok := parseFenceOpen(line); ok {
		sp.inCodeBlock = true
		sp.fenceMarker = marker
		sp.fenceLen = length
		out.WriteString(renderCodeHeader(lang, sp.opts.Width))
		out.WriteByte('\n')
		return
	}

	// 6. Check for opening thought block
	if closeTag, ok := parseThoughtOpen(line); ok {
		sp.inThoughtBlock = true
		sp.thoughtCloseTag = closeTag
		tagHeader := lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("#64748B")).Render("💭 Reasoning:")
		out.WriteString(tagHeader + "\n")
		return
	}

	// 7. Check for candidate Markdown table header
	trimmed := strings.TrimSpace(line)
	if IsTableRow(trimmed) {
		sp.pendingTableHeader = trimmed
		return
	}

	// 8. Normal Markdown block/inline line
	sp.renderNormalLine(line, out)
}

func (sp *StreamProcessor) renderNormalLine(line string, out *strings.Builder) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		out.WriteByte('\n')
		return
	}

	// Horizontal rules: ---, ***, ___
	if isHorizontalRule(trimmed) {
		out.WriteString(renderHorizontalRule(sp.opts.Width))
		out.WriteByte('\n')
		return
	}

	// ATX Headings: # .. ######
	if sub := headingRegex.FindStringSubmatch(line); len(sub) == 3 {
		level := len(sub[1])
		title := stripHeaderBoldMarkers(sub[2])
		out.WriteString(renderHeading(level, title, sp.opts.Width))
		out.WriteByte('\n')
		return
	}

	// Blockquotes: > or >>
	if sub := blockquoteRegex.FindStringSubmatch(line); len(sub) == 3 {
		depth := strings.Count(sub[1], ">")
		content := strings.TrimSpace(sub[2])
		out.WriteString(renderBlockquote(depth, content, sp.opts.Width))
		out.WriteByte('\n')
		return
	}

	// Ordered list: 1. item
	if sub := orderedListRegex.FindStringSubmatch(line); len(sub) == 4 {
		indent := expandTabs(sub[1])
		marker := sub[2]
		body := sub[3]
		out.WriteString(renderOrderedListItem(indent, marker, body, sp.opts.Width))
		out.WriteByte('\n')
		return
	}

	// Unordered / Task list: - item, - [x] item
	if sub := bulletListRegex.FindStringSubmatch(line); len(sub) == 4 {
		indent := expandTabs(sub[1])
		body := sub[3]
		out.WriteString(renderBulletListItem(indent, body, sp.opts.Width))
		out.WriteByte('\n')
		return
	}

	// Paragraph / plain text with inline markdown
	rendered := renderInline(line, inlineState{})
	if sp.opts.Width > 0 {
		rendered = WrapANSI(rendered, sp.opts.Width)
	}
	out.WriteString(rendered)
	out.WriteByte('\n')
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func expandTabs(s string) string {
	return strings.ReplaceAll(s, "\t", "  ")
}

func parseFenceOpen(line string) (marker byte, length int, lang string, ok bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || len(trimmed) < 3 {
		return 0, 0, "", false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	n := countRun(trimmed, 0, ch)
	if n < 3 {
		return 0, 0, "", false
	}
	info := strings.TrimSpace(trimmed[n:])
	if ch == '`' && strings.ContainsRune(info, '`') {
		return 0, 0, "", false
	}
	if fields := strings.Fields(info); len(fields) > 0 {
		info = fields[0]
	}
	return ch, n, info, true
}

func isFenceClose(line string, marker byte, minLen int) bool {
	if marker == 0 {
		return false
	}
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return false
	}
	n := countRun(trimmed, 0, marker)
	if n < minLen {
		return false
	}
	return strings.TrimSpace(trimmed[n:]) == ""
}

func parseThoughtOpen(line string) (closeTag string, ok bool) {
	lower := strings.ToLower(strings.TrimSpace(line))
	for _, tag := range []string{"thought", "think", "reasoning", "reflection"} {
		if lower == "<"+tag+">" {
			return "</" + tag + ">", true
		}
	}
	return "", false
}

func isHorizontalRule(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	var marker byte
	count := 0
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == ' ' || c == '\t' {
			continue
		}
		if marker == 0 {
			if c != '-' && c != '*' && c != '_' {
				return false
			}
			marker = c
		} else if c != marker {
			return false
		}
		count++
	}
	return count >= 3
}

func stripHeaderBoldMarkers(title string) string {
	s := strings.ReplaceAll(title, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	return strings.TrimSpace(s)
}

func renderHorizontalRule(width int) string {
	w := 48
	if width > 0 && width < w {
		w = width
	}
	if w < 4 {
		w = 4
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#475569")).Render(strings.Repeat("─", w))
}

func renderHeading(level int, title string, width int) string {
	var fg lipgloss.Color
	var prefix string
	switch level {
	case 1:
		fg = lipgloss.Color("#F59E0B") // Amber
	case 2:
		fg = lipgloss.Color("#38BDF8") // Sky Cyan
		prefix = "▸ "
	case 3:
		fg = lipgloss.Color("#A855F7") // Purple
		prefix = "• "
	default:
		fg = lipgloss.Color("#34D399") // Emerald
	}

	renderedTitle := renderInline(title, inlineState{bold: true, fg: fg})
	if prefix != "" {
		renderedTitle = lipgloss.NewStyle().Bold(true).Foreground(fg).Render(prefix) + renderedTitle
	}
	if width > 0 {
		renderedTitle = WrapANSI(renderedTitle, width)
	}

	if level == 1 {
		ruleLen := ansi.StringWidth(renderedTitle)
		if width > 0 && ruleLen > width {
			ruleLen = width
		}
		if ruleLen < 8 {
			ruleLen = 8
		}
		underline := lipgloss.NewStyle().Foreground(lipgloss.Color("#B45309")).Render(strings.Repeat("━", ruleLen))
		return renderedTitle + "\n" + underline
	}
	return renderedTitle
}

func renderBlockquote(depth int, content string, width int) string {
	barStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#818CF8"))
	bar := strings.Repeat(barStyle.Render("▎ "), depth)
	prefixWidth := depth * 2

	body := renderInline(content, inlineState{italic: true, fg: lipgloss.Color("#CBD5E1")})
	if width > 0 && width-prefixWidth >= 8 {
		body = WrapANSI(body, width-prefixWidth)
	}

	lines := strings.Split(body, "\n")
	for i, l := range lines {
		lines[i] = bar + l
	}
	return strings.Join(lines, "\n")
}

func renderOrderedListItem(indent, marker, body string, width int) string {
	markerStyled := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F59E0B")).Render(marker)
	prefix := indent + markerStyled + " "
	prefixWidth := len(indent) + len(marker) + 1
	hanging := strings.Repeat(" ", prefixWidth)

	return wrapWithHangingIndent(prefix, hanging, prefixWidth, renderInline(body, inlineState{}), width)
}

func renderBulletListItem(indent, body string, width int) string {
	var bullet string
	var bulletWidth int

	switch {
	case strings.HasPrefix(body, "[ ] "):
		bullet = lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")).Render("☐")
		body = body[4:]
		bulletWidth = 1
	case strings.HasPrefix(body, "[x] ") || strings.HasPrefix(body, "[X] "):
		bullet = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#34D399")).Render("☑")
		body = body[4:]
		bulletWidth = 1
	default:
		depth := len(indent) / 2
		switch depth {
		case 0:
			bullet = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8")).Render("•")
		case 1:
			bullet = lipgloss.NewStyle().Foreground(lipgloss.Color("#A855F7")).Render("◦")
		default:
			bullet = lipgloss.NewStyle().Foreground(lipgloss.Color("#94A3B8")).Render("▪")
		}
		bulletWidth = 1
	}

	prefix := indent + bullet + " "
	prefixWidth := len(indent) + bulletWidth + 1
	hanging := strings.Repeat(" ", prefixWidth)

	return wrapWithHangingIndent(prefix, hanging, prefixWidth, renderInline(body, inlineState{}), width)
}

func wrapWithHangingIndent(firstPrefix, hangingPrefix string, prefixWidth int, body string, width int) string {
	if width <= 0 || width-prefixWidth < 8 {
		return firstPrefix + body
	}
	wrapped := WrapANSI(body, width-prefixWidth)
	lines := strings.Split(wrapped, "\n")
	for i, l := range lines {
		if i == 0 {
			lines[i] = firstPrefix + l
		} else {
			lines[i] = hangingPrefix + l
		}
	}
	return strings.Join(lines, "\n")
}

func codeBorderWidth(width int) int {
	w := 56
	if width > 0 {
		w = width
		if w > 72 {
			w = 72
		}
	}
	if w < 16 {
		w = 16
	}
	return w
}

func renderCodeHeader(lang string, width int) string {
	borderStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#475569"))
	langStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#38BDF8"))
	total := codeBorderWidth(width)

	if lang == "" {
		return borderStyle.Render("┌" + strings.Repeat("─", total-1))
	}
	label := " " + lang + " "
	dashCount := total - 2 - len(label)
	if dashCount < 3 {
		dashCount = 3
	}
	return borderStyle.Render("┌─") + langStyle.Render(label) + borderStyle.Render(strings.Repeat("─", dashCount))
}

func renderCodeLine(line string, width int) string {
	gutter := lipgloss.NewStyle().Foreground(lipgloss.Color("#475569")).Render("│ ")
	codeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#E2E8F0"))

	expanded := strings.ReplaceAll(line, "\t", "    ")
	if width > 0 && width > 6 && ansi.StringWidth(expanded) > width-2 {
		wrapped := strings.Split(ansi.Wrap(expanded, width-2, ""), "\n")
		for i, wl := range wrapped {
			wrapped[i] = gutter + codeStyle.Render(wl)
		}
		return strings.Join(wrapped, "\n")
	}
	return gutter + codeStyle.Render(expanded)
}

func renderCodeFooter(width int) string {
	total := codeBorderWidth(width)
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#475569")).Render("└" + strings.Repeat("─", total-1))
}

func renderThoughtLine(line string, width int) string {
	gutter := lipgloss.NewStyle().Foreground(lipgloss.Color("#475569")).Render("┆ ")
	thoughtStyle := lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("#64748B"))
	if width > 0 && width > 6 && ansi.StringWidth(line) > width-2 {
		wrapped := strings.Split(ansi.Wrap(line, width-2, ""), "\n")
		for i, wl := range wrapped {
			wrapped[i] = gutter + thoughtStyle.Render(wl)
		}
		return strings.Join(wrapped, "\n")
	}
	return gutter + thoughtStyle.Render(line)
}
