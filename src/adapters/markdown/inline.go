package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
)

type inlineState struct {
	bold      bool
	italic    bool
	strike    bool
	underline bool
	fg        lipgloss.Color
	bg        lipgloss.Color
}

func (st inlineState) style() lipgloss.Style {
	s := lipgloss.NewStyle()
	if st.bold {
		s = s.Bold(true)
	}
	if st.italic {
		s = s.Italic(true)
	}
	if st.strike {
		s = s.Strikethrough(true)
	}
	if st.underline {
		s = s.Underline(true)
	}
	if st.fg != "" {
		s = s.Foreground(st.fg)
	}
	if st.bg != "" {
		s = s.Background(st.bg)
	}
	return s
}

func (st inlineState) isZero() bool {
	return !st.bold && !st.italic && !st.strike && !st.underline && st.fg == "" && st.bg == ""
}

func (st inlineState) renderText(text string) string {
	if text == "" {
		return ""
	}
	if st.isZero() {
		return text
	}
	return st.style().Render(text)
}

// renderInline parses CommonMark/GFM inline syntax on a single line and returns ANSI-styled text.
func renderInline(input string, base inlineState) string {
	var out strings.Builder
	var plain strings.Builder

	flushPlain := func() {
		if plain.Len() > 0 {
			out.WriteString(base.renderText(plain.String()))
			plain.Reset()
		}
	}

	i := 0
	for i < len(input) {
		ch := input[i]

		// 1. Backslash escapes for ASCII punctuation
		if ch == '\\' && i+1 < len(input) && isEscapablePunct(input[i+1]) {
			plain.WriteByte(input[i+1])
			i += 2
			continue
		}

		// 2. Inline code spans (`code` or ``code``)
		if ch == '`' {
			ticks := countRun(input, i, '`')
			if endIdx := findClosingBackticks(input, i+ticks, ticks); endIdx >= 0 {
				flushPlain()
				code := input[i+ticks : endIdx]
				if len(code) >= 2 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
					code = code[1 : len(code)-1]
				}
				codeState := base
				codeState.fg = lipgloss.Color("#67E8F9") // Bright cyan for inline code
				out.WriteString(codeState.renderText(code))
				i = endIdx + ticks
				continue
			}
			plain.WriteString(input[i : i+ticks])
			i += ticks
			continue
		}

		// 3. Images ![alt](url)
		if ch == '!' && i+1 < len(input) && input[i+1] == '[' {
			if alt, url, endIdx, ok := parseMarkdownLink(input, i+1); ok {
				flushPlain()
				labelState := base
				labelState.fg = lipgloss.Color("#38BDF8")
				out.WriteString(labelState.renderText("🖼 " + alt))
				if url != "" && url != alt {
					urlState := inlineState{fg: lipgloss.Color("#64748B")}
					out.WriteString(urlState.renderText(" (" + url + ")"))
				}
				i = endIdx
				continue
			}
		}

		// 4. Links [label](url)
		if ch == '[' {
			if label, url, endIdx, ok := parseMarkdownLink(input, i); ok {
				flushPlain()
				linkState := base
				linkState.fg = lipgloss.Color("#38BDF8")
				linkState.underline = true
				out.WriteString(renderInline(label, linkState))
				if url != "" && url != label {
					urlState := inlineState{fg: lipgloss.Color("#64748B")}
					out.WriteString(urlState.renderText(" (" + url + ")"))
				}
				i = endIdx
				continue
			}
		}

		// 5. Strikethrough ~~text~~
		if ch == '~' && i+1 < len(input) && input[i+1] == '~' {
			if i+2 < len(input) && !isASCIIWhitespace(input[i+2]) {
				if endIdx := findClosingDelimiter(input, i+2, '~', 2, false); endIdx > i+2 {
					flushPlain()
					strikeState := base
					strikeState.strike = true
					if strikeState.fg == "" {
						strikeState.fg = lipgloss.Color("#94A3B8")
					}
					out.WriteString(renderInline(input[i+2:endIdx], strikeState))
					i = endIdx + 2
					continue
				}
			}
		}

		// 6. Emphasis (* or _)
		if ch == '*' || ch == '_' {
			runLen := countRun(input, i, ch)
			wordBoundaryOK := true
			if ch == '_' && i > 0 {
				prevRune, _ := utf8.DecodeLastRuneInString(input[:i])
				wordBoundaryOK = !isWordRune(prevRune)
			}

			if wordBoundaryOK && runLen <= 3 && i+runLen < len(input) && !isASCIIWhitespace(input[i+runLen]) {
				requireEndBoundary := ch == '_'
				if endIdx := findClosingDelimiter(input, i+runLen, ch, runLen, requireEndBoundary); endIdx > i+runLen {
					flushPlain()
					nextState := base
					switch runLen {
					case 1:
						nextState.italic = true
					case 2:
						nextState.bold = true
					case 3:
						nextState.bold = true
						nextState.italic = true
					}
					out.WriteString(renderInline(input[i+runLen:endIdx], nextState))
					i = endIdx + runLen
					continue
				}
			}

			// Emit literal delimiter run if unmatched
			plain.WriteString(input[i : i+runLen])
			i += runLen
			continue
		}

		// 7. Plain rune
		_, size := utf8.DecodeRuneInString(input[i:])
		if size <= 0 {
			size = 1
		}
		plain.WriteString(input[i : i+size])
		i += size
	}

	flushPlain()
	return out.String()
}

func isEscapablePunct(b byte) bool {
	switch b {
	case '\\', '`', '*', '_', '{', '}', '[', ']', '(', ')', '#', '+', '-', '.', '!', '|', '~', '>':
		return true
	default:
		return false
	}
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func countRun(s string, start int, ch byte) int {
	n := 0
	for start+n < len(s) && s[start+n] == ch {
		n++
	}
	return n
}

func findClosingBackticks(s string, start int, count int) int {
	for i := start; i < len(s); {
		if s[i] == '`' {
			n := countRun(s, i, '`')
			if n == count {
				return i
			}
			i += n
			continue
		}
		i++
	}
	return -1
}

func findClosingDelimiter(s string, start int, delim byte, count int, requireWordEnd bool) int {
	for i := start; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		// Skip inline code spans while searching for closing emphasis
		if s[i] == '`' {
			ticks := countRun(s, i, '`')
			if endCode := findClosingBackticks(s, i+ticks, ticks); endCode >= 0 {
				i = endCode + ticks
				continue
			}
			i += ticks
			continue
		}
		if s[i] == delim {
			n := countRun(s, i, delim)
			if n >= count && i > start && !isASCIIWhitespace(s[i-1]) {
				closePos := i + n - count
				if requireWordEnd && i+n < len(s) {
					nextRune, _ := utf8.DecodeRuneInString(s[i+n:])
					if isWordRune(nextRune) {
						i += n
						continue
					}
				}
				return closePos
			}
			i += n
			continue
		}
		i++
	}
	return -1
}

func parseMarkdownLink(s string, openBracket int) (label string, url string, endIdx int, ok bool) {
	if openBracket >= len(s) || s[openBracket] != '[' {
		return "", "", 0, false
	}

	depth := 1
	closeBracket := -1
	for i := openBracket + 1; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] == '`' {
			ticks := countRun(s, i, '`')
			if endCode := findClosingBackticks(s, i+ticks, ticks); endCode >= 0 {
				i = endCode + ticks
				continue
			}
			i += ticks
			continue
		}
		if s[i] == '[' {
			depth++
		} else if s[i] == ']' {
			depth--
			if depth == 0 {
				closeBracket = i
				break
			}
		}
		i++
	}

	if closeBracket < 0 || closeBracket+1 >= len(s) || s[closeBracket+1] != '(' {
		return "", "", 0, false
	}

	parenDepth := 1
	closeParen := -1
	for i := closeBracket + 2; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '(' {
			parenDepth++
		} else if s[i] == ')' {
			parenDepth--
			if parenDepth == 0 {
				closeParen = i
				break
			}
		} else if isASCIIWhitespace(s[i]) && parenDepth == 1 {
			// Stop URL at optional title like [label](url "title")
			urlPart := strings.TrimSpace(s[closeBracket+2 : i])
			// Find closing ')'
			for j := i; j < len(s); j++ {
				if s[j] == ')' {
					return s[openBracket+1 : closeBracket], urlPart, j + 1, true
				}
			}
			return "", "", 0, false
		}
	}

	if closeParen < 0 {
		return "", "", 0, false
	}

	return s[openBracket+1 : closeBracket], strings.TrimSpace(s[closeBracket+2 : closeParen]), closeParen + 1, true
}
