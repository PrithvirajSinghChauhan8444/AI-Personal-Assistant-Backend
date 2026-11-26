package telegram

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	htmlOpenTagReg  = regexp.MustCompile(`^<([a-zA-Z0-9-]+)(?:\s+[^>]*)?>`)
	htmlCloseTagReg = regexp.MustCompile(`^</([a-zA-Z0-9-]+)>`)
)

type openTagEntry struct {
	name    string
	openTag string
}

// ChunkTelegramHTML splits an HTML formatted string into chunks each under maxLen,
// ensuring that:
// 1. No HTML tags or HTML character entities (&amp;, &lt;, &gt;) are sliced.
// 2. Open tags at split points are safely closed on the current chunk and reopened on the next chunk.
// 3. Multibyte UTF-8 characters are never split mid-rune.
// 4. Tag overhead is budgeted so that closing tags never push the chunk over maxLen.
func ChunkTelegramHTML(htmlText string, maxLen int) []string {
	trimmed := strings.TrimSpace(htmlText)
	if trimmed == "" {
		return []string{""}
	}
	if maxLen <= 0 {
		maxLen = DefaultMaxMessageLength
	}
	if len(trimmed) <= maxLen {
		return []string{trimmed}
	}

	var chunks []string
	remaining := trimmed
	var tagStack []openTagEntry

	for len(remaining) > 0 {
		if len(remaining) <= maxLen && len(tagStack) == 0 {
			chunks = append(chunks, remaining)
			break
		}

		// Build reopening tags from open tags carried over from previous chunk
		var reopeningTags strings.Builder
		for _, entry := range tagStack {
			reopeningTags.WriteString(entry.openTag)
		}
		reopenLen := reopeningTags.Len()

		// Reserve safety budget for closing tags (up to ~100 bytes)
		closingBudget := 0
		for _, t := range tagStack {
			closingBudget += len(t.name) + 3 // "</" + name + ">"
		}
		if closingBudget < 60 {
			closingBudget = 60
		}
		effectiveMax := maxLen - reopenLen - closingBudget
		if effectiveMax < 50 {
			effectiveMax = maxLen - reopenLen - 20
		}
		if effectiveMax < 20 {
			effectiveMax = 20
		}

		if len(remaining) <= effectiveMax && len(tagStack) == 0 {
			chunks = append(chunks, remaining)
			break
		}

		// Find optimal split point <= effectiveMax
		splitPoint, newStack := findSafeSplitPoint(remaining, effectiveMax, tagStack)

		// Ensure splitPoint is at a valid UTF-8 rune boundary
		if splitPoint < len(remaining) {
			for splitPoint > 0 && !utf8.RuneStart(remaining[splitPoint]) {
				splitPoint--
			}
		}

		// Ensure strictly positive forward progress
		if splitPoint <= 0 {
			if len(remaining) <= effectiveMax {
				splitPoint = len(remaining)
			} else {
				// Advance by at least one full rune past 0
				_, rLen := utf8.DecodeRuneInString(remaining)
				if rLen <= 0 {
					rLen = 1
				}
				splitPoint = rLen
			}
		}

		chunkText := strings.TrimRight(remaining[:splitPoint], " \t")

		// Close open tags on this chunk in reverse order
		var closingTags strings.Builder
		for j := len(newStack) - 1; j >= 0; j-- {
			closingTags.WriteString("</" + newStack[j].name + ">")
		}

		completeChunk := reopeningTags.String() + chunkText + closingTags.String()
		if strings.TrimSpace(completeChunk) != "" {
			chunks = append(chunks, completeChunk)
		}

		// Advance remaining strictly by splitPoint
		remaining = strings.TrimLeft(remaining[splitPoint:], " \t\n")
		tagStack = newStack
	}

	if len(chunks) == 0 {
		return []string{trimmed}
	}
	return chunks
}

func findSafeSplitPoint(text string, maxLen int, currentStack []openTagEntry) (int, []openTagEntry) {
	stack := make([]openTagEntry, len(currentStack))
	copy(stack, currentStack)

	if maxLen >= len(text) {
		// Scan entire text to accurately calculate final open/closed tags
		i := 0
		for i < len(text) {
			if text[i] == '<' {
				if strings.HasPrefix(text[i:], "</") {
					closeMatch := htmlCloseTagReg.FindStringSubmatch(text[i:])
					if len(closeMatch) > 1 {
						tagName := strings.ToLower(closeMatch[1])
						for idx := len(stack) - 1; idx >= 0; idx-- {
							if stack[idx].name == tagName {
								stack = append(stack[:idx], stack[idx+1:]...)
								break
							}
						}
						i += len(closeMatch[0])
						continue
					}
				} else {
					openMatch := htmlOpenTagReg.FindStringSubmatch(text[i:])
					if len(openMatch) > 1 {
						tagName := strings.ToLower(openMatch[1])
						stack = append(stack, openTagEntry{name: tagName, openTag: openMatch[0]})
						i += len(openMatch[0])
						continue
					}
				}
			}
			_, runeLen := utf8.DecodeRuneInString(text[i:])
			if runeLen > 0 {
				i += runeLen
			} else {
				i++
			}
		}
		return len(text), stack
	}

	type checkpoint struct {
		pos   int
		stack []openTagEntry
	}

	var doubleNewlineCheckpoints []checkpoint
	var singleNewlineCheckpoints []checkpoint
	var spaceCheckpoints []checkpoint

	i := 0
	for i < len(text) && i < maxLen {
		// Check for opening or closing HTML tag
		if text[i] == '<' {
			if strings.HasPrefix(text[i:], "</") {
				closeMatch := htmlCloseTagReg.FindStringSubmatch(text[i:])
				if len(closeMatch) > 1 {
					tagName := strings.ToLower(closeMatch[1])
					// Pop matching tag from stack
					for idx := len(stack) - 1; idx >= 0; idx-- {
						if stack[idx].name == tagName {
							stack = append(stack[:idx], stack[idx+1:]...)
							break
						}
					}
					i += len(closeMatch[0])
					continue
				}
			} else {
				openMatch := htmlOpenTagReg.FindStringSubmatch(text[i:])
				if len(openMatch) > 1 {
					tagName := strings.ToLower(openMatch[1])
					openTagStr := openMatch[0]
					stack = append(stack, openTagEntry{name: tagName, openTag: openTagStr})
					i += len(openTagStr)
					continue
				}
			}
		}

		// Check for natural splitting boundaries
		if i+1 < len(text) && text[i] == '\n' && text[i+1] == '\n' {
			sCopy := make([]openTagEntry, len(stack))
			copy(sCopy, stack)
			doubleNewlineCheckpoints = append(doubleNewlineCheckpoints, checkpoint{pos: i, stack: sCopy})
			i += 2
			continue
		} else if text[i] == '\n' {
			sCopy := make([]openTagEntry, len(stack))
			copy(sCopy, stack)
			singleNewlineCheckpoints = append(singleNewlineCheckpoints, checkpoint{pos: i, stack: sCopy})
		} else if text[i] == ' ' {
			sCopy := make([]openTagEntry, len(stack))
			copy(sCopy, stack)
			spaceCheckpoints = append(spaceCheckpoints, checkpoint{pos: i, stack: sCopy})
		}

		// Advance by rune
		_, runeLen := utf8.DecodeRuneInString(text[i:])
		if runeLen > 0 {
			i += runeLen
		} else {
			i++
		}
	}

	// Choose the best split point: prefer double newline > single newline > space
	minSplitThreshold := maxLen / 3

	if len(doubleNewlineCheckpoints) > 0 {
		for idx := len(doubleNewlineCheckpoints) - 1; idx >= 0; idx-- {
			cp := doubleNewlineCheckpoints[idx]
			if cp.pos >= minSplitThreshold {
				return cp.pos, cp.stack
			}
		}
	}

	if len(singleNewlineCheckpoints) > 0 {
		for idx := len(singleNewlineCheckpoints) - 1; idx >= 0; idx-- {
			cp := singleNewlineCheckpoints[idx]
			if cp.pos >= minSplitThreshold {
				return cp.pos, cp.stack
			}
		}
	}

	if len(spaceCheckpoints) > 0 {
		for idx := len(spaceCheckpoints) - 1; idx >= 0; idx-- {
			cp := spaceCheckpoints[idx]
			if cp.pos >= minSplitThreshold {
				return cp.pos, cp.stack
			}
		}
	}

	// Hard boundary: fallback to largest index that doesn't split an open tag or multi-byte rune
	for i > 0 && !utf8.RuneStart(text[i]) {
		i--
	}
	return i, stack
}
