package telegram

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

var (
	headerH1Regex       = regexp.MustCompile(`(?m)^#\s+(.+)$`)
	headerH2Regex       = regexp.MustCompile(`(?m)^##\s+(.+)$`)
	headerH3Regex       = regexp.MustCompile(`(?m)^###\s+(.+)$`)
	headerH4Regex       = regexp.MustCompile(`(?m)^####+\s+(.+)$`)
	horizontalRuleReg   = regexp.MustCompile(`(?m)^[ \t]*(?:---+|\*\*\*+|___+)[ \t]*$`)
	boldRegex           = regexp.MustCompile(`(?s)\*\*(.+?)\*\*`)
	boldUnderRegex      = regexp.MustCompile(`(?s)__(.+?)__`)
	strikeRegex         = regexp.MustCompile(`(?s)~~(.+?)~~`)
	bulletListRegex     = regexp.MustCompile(`(?m)^([ \t]*)[-*+][ \t]+(.*)$`)
	thoughtBlockRegex   = regexp.MustCompile(`(?is)<(?:thought|reasoning|think|reflection)>(.*?)</(?:thought|reasoning|think|reflection)>`)
	codeBlockFenceRegex = regexp.MustCompile("(?s)(?:```|~~~)([a-zA-Z0-9_\\-+.]*)\n?(.*?)(?:```|~~~)")
	inlineCodeRegex     = regexp.MustCompile("`([^`\n]+)`")
	markdownLinkRegex   = regexp.MustCompile(`\[([^\]]+)\]\(([^\s)]+)\)`)
	htmlTagRegex        = regexp.MustCompile(`<[^>]*>`)

	// Word boundary italic matching: avoids mangling snake_case (e.g. user_id, api_key_secret)
	italicAsteriskRegex = regexp.MustCompile(`(?s)(?:^|[^\w*])\*([^\s*](?:.*?)[^\s*]?)\*(?:[^\w*]|$)`)
	italicUnderRegex    = regexp.MustCompile(`(?s)(?:^|[^\w_])_([^\s_](?:.*?)[^\s_]?)_(?:[^\w_]|$)`)
)

type placeholderEntry struct {
	token   string
	content string
}

type placeholderStore struct {
	entries []placeholderEntry
}

func (s *placeholderStore) add(prefix string, content string) string {
	idx := len(s.entries)
	token := fmt.Sprintf("@@TG_%s_%d@@", prefix, idx)
	s.entries = append(s.entries, placeholderEntry{token: token, content: content})
	return token
}

// FormatToTelegramHTML converts CommonMark/GFM markdown text into valid Telegram HTML.
// It ensures that:
// 1. Raw user/model text is safely escaped (&, <, >) to guarantee 100% parse safety.
// 2. Code fences, inline code, and reasoning traces are protected from formatting interference.
// 3. Tables are converted adaptively (Unicode box or mobile cards) and preserved as placeholders.
// 4. Nested bold tags in headers are stripped to prevent Telegram entity parser rejections.
// 5. Unsupported URL schemes (like file:///) are safely converted to prevent parse errors.
// 6. Indentation in lists and horizontal dividers are rendered cleanly.
func FormatToTelegramHTML(input string) string {
	trimmedInput := strings.TrimSpace(input)
	if trimmedInput == "" {
		return ""
	}

	// Step 1: Normalize CRLF and auto-close unclosed markdown blocks
	normalized := strings.ReplaceAll(trimmedInput, "\r\n", "\n")
	normalized = ensureClosedCodeFences(normalized)
	normalized = ensureClosedThoughtBlocks(normalized)

	store := &placeholderStore{}

	// Step 2: Extract code blocks into placeholders first
	textWithPlaceholders := codeBlockFenceRegex.ReplaceAllStringFunc(normalized, func(match string) string {
		sub := codeBlockFenceRegex.FindStringSubmatch(match)
		lang := ""
		content := ""
		if len(sub) > 1 {
			lang = strings.TrimSpace(sub[1])
		}
		if len(sub) > 2 {
			content = sub[2]
		}
		escapedCode := escapeTelegramHTML(content)
		var blockHTML string
		if lang != "" {
			blockHTML = fmt.Sprintf("<pre><code class=\"language-%s\">%s</code></pre>", escapeTelegramHTML(lang), escapedCode)
		} else {
			blockHTML = fmt.Sprintf("<pre>%s</pre>", escapedCode)
		}
		return store.add("CODE", blockHTML)
	})

	// Extract inline code into placeholders
	textWithPlaceholders = inlineCodeRegex.ReplaceAllStringFunc(textWithPlaceholders, func(match string) string {
		sub := inlineCodeRegex.FindStringSubmatch(match)
		content := ""
		if len(sub) > 1 {
			content = sub[1]
		}
		escapedInline := fmt.Sprintf("<code>%s</code>", escapeTelegramHTML(content))
		return store.add("INLINE", escapedInline)
	})

	// Extract reasoning / thought blocks into placeholders (<think>, <thought>, <reasoning>, <reflection>)
	textWithPlaceholders = thoughtBlockRegex.ReplaceAllStringFunc(textWithPlaceholders, func(match string) string {
		sub := thoughtBlockRegex.FindStringSubmatch(match)
		content := ""
		if len(sub) > 1 {
			content = strings.TrimSpace(sub[1])
		}
		thoughtHTML := fmt.Sprintf("<blockquote expandable><b>💭 Reasoning Trace:</b>\n%s</blockquote>", escapeTelegramHTML(content))
		return store.add("THOUGHT", thoughtHTML)
	})

	// Extract Markdown tables and format them into placeholders
	textWithPlaceholders = extractAndFormatTables(textWithPlaceholders, store)

	// Step 3: Escape raw text to guarantee HTML safety (&, <, >)
	// Placeholders use ___TG_*_d___ which contains no HTML entities and remains intact
	escapedText := escapeTelegramHTML(textWithPlaceholders)

	// Step 4: Convert Markdown structures to valid Telegram HTML tags
	// Horizontal rules: convert to clean visual divider
	escapedText = horizontalRuleReg.ReplaceAllString(escapedText, "\n<pre>──────────────────────────</pre>\n")

	// Headers: convert with icons, ensuring any bold syntax inside the title is stripped
	// to prevent invalid nested <b> tags which crash Telegram's entity parser
	escapedText = headerH1Regex.ReplaceAllStringFunc(escapedText, func(m string) string {
		sub := headerH1Regex.FindStringSubmatch(m)
		title := sanitizeHeaderTitle(sub[1])
		return fmt.Sprintf("<b>📌 %s</b>\n", title)
	})
	escapedText = headerH2Regex.ReplaceAllStringFunc(escapedText, func(m string) string {
		sub := headerH2Regex.FindStringSubmatch(m)
		title := sanitizeHeaderTitle(sub[1])
		return fmt.Sprintf("<b>🔹 %s</b>\n", title)
	})
	escapedText = headerH3Regex.ReplaceAllStringFunc(escapedText, func(m string) string {
		sub := headerH3Regex.FindStringSubmatch(m)
		title := sanitizeHeaderTitle(sub[1])
		return fmt.Sprintf("<b>▸ %s</b>\n", title)
	})
	escapedText = headerH4Regex.ReplaceAllStringFunc(escapedText, func(m string) string {
		sub := headerH4Regex.FindStringSubmatch(m)
		title := sanitizeHeaderTitle(sub[1])
		return fmt.Sprintf("<b>• %s</b>\n", title)
	})

	// Bold text
	escapedText = boldRegex.ReplaceAllString(escapedText, "<b>$1</b>")
	escapedText = boldUnderRegex.ReplaceAllString(escapedText, "<b>$1</b>")

	// Strikethrough
	escapedText = strikeRegex.ReplaceAllString(escapedText, "<s>$1</s>")

	// Links: Telegram strictly permits only http://, https://, and tg:// schemes in <a href="...">
	// Local file links (file:///) cause Telegram API entity parse rejections; convert them safely to monospace text
	escapedText = markdownLinkRegex.ReplaceAllStringFunc(escapedText, func(m string) string {
		sub := markdownLinkRegex.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		label := sub[1]
		url := sub[2]

		lowerURL := strings.ToLower(url)
		if strings.HasPrefix(lowerURL, "http://") || strings.HasPrefix(lowerURL, "https://") || strings.HasPrefix(lowerURL, "tg://") {
			return fmt.Sprintf("<a href=\"%s\">%s</a>", url, label)
		}
		if strings.HasPrefix(lowerURL, "file://") {
			cleanPath := strings.TrimPrefix(url, "file://")
			return fmt.Sprintf("%s (<code>%s</code>)", label, cleanPath)
		}
		return fmt.Sprintf("%s (<code>%s</code>)", label, url)
	})

	// Bullet lists with hierarchical indentation preserved
	escapedText = bulletListRegex.ReplaceAllStringFunc(escapedText, func(m string) string {
		sub := bulletListRegex.FindStringSubmatch(m)
		indent := sub[1]
		content := sub[2]
		// Convert every 2 spaces / 1 tab of indentation into 2 spaces
		indentSpaces := strings.Count(indent, "  ") + strings.Count(indent, "\t")
		prefix := strings.Repeat("  ", indentSpaces)
		return fmt.Sprintf("%s• %s", prefix, content)
	})

	// Italics: safely convert asterisks and underscores without touching snake_case identifiers
	escapedText = convertItalics(escapedText)

	// Blockquotes
	escapedText = convertBlockquotes(escapedText)

	// Step 5: Restore all placeholders in reverse order
	for i := len(store.entries) - 1; i >= 0; i-- {
		entry := store.entries[i]
		escapedText = strings.ReplaceAll(escapedText, entry.token, entry.content)
	}

	return strings.TrimSpace(escapedText)
}

func sanitizeHeaderTitle(title string) string {
	// Strip bold markers from within header title to prevent nested <b> tags
	s := strings.ReplaceAll(title, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	return strings.TrimSpace(s)
}

func ensureClosedCodeFences(s string) string {
	fences := 0
	lines := strings.Split(s, "\n")
	for _, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fences++
		}
	}
	if fences%2 != 0 {
		return s + "\n```"
	}
	return s
}

func ensureClosedThoughtBlocks(s string) string {
	tags := []string{"think", "thought", "reasoning", "reflection"}
	for _, tag := range tags {
		openCount := strings.Count(strings.ToLower(s), "<"+tag+">")
		closeCount := strings.Count(strings.ToLower(s), "</"+tag+">")
		if openCount > closeCount {
			s += fmt.Sprintf("\n</%s>", tag)
		}
	}
	return s
}

func extractAndFormatTables(text string, store *placeholderStore) string {
	lines := strings.Split(text, "\n")
	var result []string
	i := 0

	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// Check if this could be the start of a table (contains | and has a following separator row)
		if isTableRow(trimmed) && i+1 < len(lines) && isTableSeparatorRow(strings.TrimSpace(lines[i+1])) {
			var tableLines []string
			tableLines = append(tableLines, trimmed)
			i++
			tableLines = append(tableLines, strings.TrimSpace(lines[i])) // separator
			i++

			for i < len(lines) {
				rowTrimmed := strings.TrimSpace(lines[i])
				if !isTableRow(rowTrimmed) {
					break
				}
				tableLines = append(tableLines, rowTrimmed)
				i++
			}

			formattedTable := renderTable(tableLines)
			token := store.add("TABLE", formattedTable)
			result = append(result, token)
		} else {
			result = append(result, line)
			i++
		}
	}

	return strings.Join(result, "\n")
}

// escapeTelegramHTML escapes only &, <, and > outside of tags.
func escapeTelegramHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// convertItalics replaces single *text* and _text_ while protecting snake_case identifiers.
func convertItalics(s string) string {
	// First handle single asterisks: *text*
	s = italicAsteriskRegex.ReplaceAllStringFunc(s, func(match string) string {
		trimmed := strings.TrimSpace(match)
		if strings.HasPrefix(trimmed, "*") && strings.HasSuffix(trimmed, "*") && len(trimmed) > 2 {
			inner := trimmed[1 : len(trimmed)-1]
			// Avoid if inner already contains asterisk
			if !strings.Contains(inner, "*") {
				prefix := match[:strings.Index(match, "*")]
				suffix := match[strings.LastIndex(match, "*")+1:]
				return prefix + "<i>" + inner + "</i>" + suffix
			}
		}
		return match
	})

	// Then handle underscores: _text_
	s = italicUnderRegex.ReplaceAllStringFunc(s, func(match string) string {
		trimmed := strings.TrimSpace(match)
		if strings.HasPrefix(trimmed, "_") && strings.HasSuffix(trimmed, "_") && len(trimmed) > 2 {
			inner := trimmed[1 : len(trimmed)-1]
			// Avoid snake_case containing multiple underscores
			if strings.Count(inner, "_") == 0 {
				prefix := match[:strings.Index(match, "_")]
				suffix := match[strings.LastIndex(match, "_")+1:]
				return prefix + "<i>" + inner + "</i>" + suffix
			}
		}
		return match
	})

	return s
}

// convertBlockquotes collects consecutive lines starting with &gt; and wraps them in <blockquote>.
func convertBlockquotes(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	var bqLines []string
	inBq := false

	flushBq := func() {
		if len(bqLines) > 0 {
			out = append(out, fmt.Sprintf("<blockquote>%s</blockquote>", strings.Join(bqLines, "\n")))
			bqLines = nil
		}
		inBq = false
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "&gt;") {
			inBq = true
			content := strings.TrimSpace(strings.TrimPrefix(trimmed, "&gt;"))
			bqLines = append(bqLines, content)
		} else {
			if inBq {
				flushBq()
			}
			out = append(out, line)
		}
	}
	if inBq {
		flushBq()
	}

	return strings.Join(out, "\n")
}

// StripHTMLTags removes all HTML tags and unescapes standard entities for raw fallback delivery.
func StripHTMLTags(s string) string {
	stripped := htmlTagRegex.ReplaceAllString(s, "")
	return html.UnescapeString(stripped)
}
