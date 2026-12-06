package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"assistant/src/skills"
)

func (a *TUIAdapter) readInputLoop(ctx context.Context, fd int, sigWin <-chan os.Signal) error {
	ch := make(chan inputChunk, 16)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := a.in.Read(buf)
			if n > 0 {
				cp := make([]byte, n)
				copy(cp, buf[:n])
				select {
				case ch <- inputChunk{data: cp}:
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				select {
				case ch <- inputChunk{err: err}:
				case <-ctx.Done():
				}
				return
			}
		}
	}()

	var pending []byte
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sigWin:
			a.updateTerminalSize(fd)
			a.renderMu.Lock()
			fmt.Fprint(a.out, "\033[2J")
			a.renderMu.Unlock()
			a.triggerRedraw()
		case chunk := <-ch:
			if len(chunk.data) > 0 {
				pending = append(pending, chunk.data...)
				var shouldExit bool
				pending, shouldExit = a.processInputBuffer(ctx, pending)
				a.triggerRedraw()
				if shouldExit {
					return nil
				}
			}
			if chunk.err != nil {
				if errors.Is(chunk.err, io.EOF) {
					return nil
				}
				return chunk.err
			}
		}
	}
}

// processInputBuffer consumes complete escape sequences and UTF-8 runes from buf,
// returning any incomplete trailing bytes to be completed on the next read.
func (a *TUIAdapter) processInputBuffer(ctx context.Context, buf []byte) ([]byte, bool) {
	i := 0
	for i < len(buf) {
		b := buf[i]

		// Handle ESC-prefixed sequences
		if b == 27 {
			if i+1 >= len(buf) {
				// Lone ESC at end of buffer: treat as Esc key
				a.handleEscapeKey(ctx)
				i++
				continue
			}

			next := buf[i+1]
			if next == '[' {
				// CSI sequence: \033[ ... <final byte 0x40..0x7E>
				end := i + 2
				for end < len(buf) && (buf[end] < 0x40 || buf[end] > 0x7E) {
					end++
				}
				if end >= len(buf) {
					// Incomplete CSI sequence; wait for more bytes unless absurdly long
					if len(buf)-i < 32 {
						return buf[i:], false
					}
					i += 2
					continue
				}
				seq := string(buf[i : end+1])
				a.handleCSISequence(seq)
				i = end + 1
				continue
			}

			if next == 'O' {
				// SS3 sequence: \033O<char>
				if i+2 >= len(buf) {
					return buf[i:], false
				}
				a.handleSS3Sequence(string(buf[i : i+3]))
				i += 3
				continue
			}

			// Alt+<key> or unknown 2-byte ESC sequence
			if next == 127 || next == 8 {
				a.deleteWordBackwards()
			}
			i += 2
			continue
		}

		// Bracketed paste mode ignores control submission and inserts text cleanly
		if a.inPaste {
			if b == '\r' || b == '\n' {
				// Normalize CRLF inside paste to single newline
				if b == '\r' && i+1 < len(buf) && buf[i+1] == '\n' {
					i++
				}
				a.insertRune('\n')
				i++
				continue
			}
		}

		// Control characters
		switch b {
		case 3: // Ctrl+C
			if a.handleCtrlC() {
				return nil, true
			}
			i++
			continue
		case 4: // Ctrl+D
			a.state.mu.Lock()
			empty := len(a.state.InputBuffer) == 0
			a.state.mu.Unlock()
			if empty {
				return nil, true
			}
			i++
			continue
		case 5: // Ctrl+E - Toggle Intercepted Mails viewer
			a.toggleMailsPane()
			i++
			continue
		case 12: // Ctrl+L - Toggle Logs pane
			a.state.mu.Lock()
			a.state.ShowLogsPane = !a.state.ShowLogsPane
			if !a.state.ShowLogsPane {
				a.state.Focus = FocusConversation
			}
			a.state.mu.Unlock()
			i++
			continue
		case 20: // Ctrl+T - Switch scroll focus between Conversation and Logs
			a.state.mu.Lock()
			if a.state.ShowLogsPane && a.state.Width >= 100 {
				if a.state.Focus == FocusConversation {
					a.state.Focus = FocusLogs
				} else {
					a.state.Focus = FocusConversation
				}
			}
			a.state.mu.Unlock()
			i++
			continue
		case 21: // Ctrl+U - Clear input line
			a.state.mu.Lock()
			a.state.InputBuffer = nil
			a.state.CursorPos = 0
			a.state.IsSuggestVisible = false
			a.state.SuggestNavigated = false
			a.state.mu.Unlock()
			i++
			continue
		case 23: // Ctrl+W - Delete word backwards
			a.deleteWordBackwards()
			i++
			continue
		case 13, 10: // Enter
			if b == 13 && i+1 < len(buf) && buf[i+1] == 10 {
				i++
			}
			if a.handleEnter(ctx) {
				return nil, true
			}
			i++
			continue
		case 9: // Tab
			a.acceptCurrentSuggestion()
			i++
			continue
		case 127, 8: // Backspace
			a.handleBackspace()
			i++
			continue
		}

		if b < 32 {
			i++
			continue
		}

		// UTF-8 rune
		if !utf8.FullRune(buf[i:]) {
			return buf[i:], false
		}
		r, size := utf8.DecodeRune(buf[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		if a.tryHandleHITLHotkey(ctx, r) {
			i += size
			continue
		}
		a.insertRune(r)
		a.updateSuggestions()
		i += size
	}

	return nil, false
}

func (a *TUIAdapter) handleCtrlC() bool {
	a.turnMu.Lock()
	cancel := a.cancelActive
	a.cancelActive = nil
	a.turnMu.Unlock()

	if cancel != nil {
		cancel()
		a.state.mu.Lock()
		a.state.IsGenerating = false
		if a.state.PendingHITL != nil && a.state.PendingHITL.RequiresSecret {
			a.state.resetSecretInputLocked()
		}
		a.state.PendingHITL = nil
		a.state.StatusMessage = ""
		a.state.mu.Unlock()
		a.state.AppendLog("SYS", "User cancelled running turn (Ctrl+C)", false)
		return false
	}

	a.state.mu.Lock()
	hasInput := len(a.state.InputBuffer) > 0
	if hasInput {
		clear(a.state.InputBuffer)
		a.state.InputBuffer = nil
		a.state.CursorPos = 0
		a.state.IsSuggestVisible = false
		a.state.SuggestNavigated = false
	}
	a.state.mu.Unlock()
	if hasInput {
		return false
	}
	return true
}

func (a *TUIAdapter) handleEscapeKey(ctx context.Context) {
	a.state.mu.Lock()
	pending := a.state.PendingHITL
	if pending != nil && pending.RequiresSecret {
		a.state.PendingHITL = nil
		a.state.resetSecretInputLocked()
		a.state.mu.Unlock()
		a.submitHITLResponse(ctx, pending, false, "")
		return
	}
	if a.state.IsSuggestVisible {
		a.state.IsSuggestVisible = false
		a.state.SuggestNavigated = false
		a.state.mu.Unlock()
		return
	}
	if a.state.ShowMailsPane {
		a.state.ShowMailsPane = false
	}
	a.state.mu.Unlock()
}

func (a *TUIAdapter) handleCSISequence(seq string) {
	switch seq {
	case "\033[200~":
		a.inPaste = true
	case "\033[201~":
		a.inPaste = false
	case "\033[A": // Up
		a.state.mu.Lock()
		if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
			if a.state.SelectedSuggest > 0 {
				a.state.SelectedSuggest--
			}
			a.state.SuggestNavigated = true
			a.state.mu.Unlock()
		} else if a.state.ShowMailsPane {
			a.state.mu.Unlock()
			a.moveMailSelection(-1)
		} else {
			a.state.mu.Unlock()
			a.navigateHistory(-1)
		}
	case "\033[B": // Down
		a.state.mu.Lock()
		if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
			if a.state.SelectedSuggest < len(a.state.Suggestions)-1 {
				a.state.SelectedSuggest++
			}
			a.state.SuggestNavigated = true
			a.state.mu.Unlock()
		} else if a.state.ShowMailsPane {
			a.state.mu.Unlock()
			a.moveMailSelection(1)
		} else {
			a.state.mu.Unlock()
			a.navigateHistory(1)
		}
	case "\033[C": // Right
		a.state.mu.Lock()
		if a.state.CursorPos < len(a.state.InputBuffer) {
			a.state.CursorPos++
		}
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033[D": // Left
		a.state.mu.Lock()
		if a.state.CursorPos > 0 {
			a.state.CursorPos--
		}
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033[Z": // Shift+Tab: switch focus
		a.state.mu.Lock()
		if a.state.ShowLogsPane && a.state.Width >= 100 {
			if a.state.Focus == FocusConversation {
				a.state.Focus = FocusLogs
			} else {
				a.state.Focus = FocusConversation
			}
		}
		a.state.mu.Unlock()
	case "\033[5~": // Page Up (focused pane)
		a.scrollFocusedPane(5)
	case "\033[6~": // Page Down (focused pane)
		a.scrollFocusedPane(-5)
	case "\033[5;2~", "\033[5;5~": // Shift/Ctrl+PgUp: scroll logs up
		a.scrollLogsPane(5)
	case "\033[6;2~", "\033[6;5~": // Shift/Ctrl+PgDn: scroll logs down
		a.scrollLogsPane(-5)
	case "\033[H", "\033[1~": // Home
		a.state.mu.Lock()
		a.state.CursorPos = 0
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033[F", "\033[4~": // End
		a.state.mu.Lock()
		a.state.CursorPos = len(a.state.InputBuffer)
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033[3~": // Delete
		a.state.mu.Lock()
		if a.state.CursorPos < len(a.state.InputBuffer) {
			idx := a.state.CursorPos
			newBuf := make([]rune, 0, len(a.state.InputBuffer)-1)
			newBuf = append(newBuf, a.state.InputBuffer[:idx]...)
			newBuf = append(newBuf, a.state.InputBuffer[idx+1:]...)
			a.state.InputBuffer = newBuf
		}
		a.state.mu.Unlock()
		a.updateSuggestions()
	}
}

func (a *TUIAdapter) handleSS3Sequence(seq string) {
	switch seq {
	case "\033OH":
		a.state.mu.Lock()
		a.state.CursorPos = 0
		a.state.mu.Unlock()
		a.updateSuggestions()
	case "\033OF":
		a.state.mu.Lock()
		a.state.CursorPos = len(a.state.InputBuffer)
		a.state.mu.Unlock()
		a.updateSuggestions()
	}
}

func (a *TUIAdapter) scrollFocusedPane(delta int) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	if a.state.ShowMailsPane {
		a.state.MailDetailScroll += delta
		if a.state.MailDetailScroll < 0 {
			a.state.MailDetailScroll = 0
		}
		if a.state.MaxMailDetailScroll > 0 && a.state.MailDetailScroll > a.state.MaxMailDetailScroll {
			a.state.MailDetailScroll = a.state.MaxMailDetailScroll
		}
		return
	}
	if a.state.Focus == FocusLogs && a.state.ShowLogsPane && a.state.Width >= 100 {
		a.state.LogsScroll += delta
		if a.state.LogsScroll < 0 {
			a.state.LogsScroll = 0
		}
		if a.state.MaxLogsScroll > 0 && a.state.LogsScroll > a.state.MaxLogsScroll {
			a.state.LogsScroll = a.state.MaxLogsScroll
		}
		return
	}
	a.state.ResponseScroll += delta
	if a.state.ResponseScroll < 0 {
		a.state.ResponseScroll = 0
	}
	if a.state.MaxResponseScroll > 0 && a.state.ResponseScroll > a.state.MaxResponseScroll {
		a.state.ResponseScroll = a.state.MaxResponseScroll
	}
}

func (a *TUIAdapter) scrollLogsPane(delta int) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	a.state.LogsScroll += delta
	if a.state.LogsScroll < 0 {
		a.state.LogsScroll = 0
	}
	if a.state.MaxLogsScroll > 0 && a.state.LogsScroll > a.state.MaxLogsScroll {
		a.state.LogsScroll = a.state.MaxLogsScroll
	}
}

func (a *TUIAdapter) handleEnter(ctx context.Context) (shouldExit bool) {
	a.state.mu.Lock()
	pending := a.state.PendingHITL
	if pending != nil && pending.RequiresSecret {
		secret := string(a.state.InputBuffer)
		if secret == "" {
			a.state.mu.Unlock()
			return false
		}
		a.state.resetSecretInputLocked()
		a.state.PendingHITL = nil
		a.state.mu.Unlock()
		a.submitHITLResponse(ctx, pending, true, secret)
		return false
	}
	if pending != nil && len(a.state.InputBuffer) == 0 {
		a.state.PendingHITL = nil
		a.state.mu.Unlock()
		a.submitHITLResponse(ctx, pending, true, "")
		return false
	}

	if a.state.IsSuggestVisible && len(a.state.Suggestions) > 0 {
		sel := a.state.Suggestions[a.state.SelectedSuggest]
		exactMatch := strings.EqualFold(a.state.ActivePrefix, sel.Token)
		if a.state.SuggestNavigated || !exactMatch {
			a.state.mu.Unlock()
			a.acceptCurrentSuggestion()
			return false
		}
	}

	prompt := strings.TrimSpace(string(a.state.InputBuffer))
	if prompt == "" {
		a.state.mu.Unlock()
		return false
	}
	a.state.resetInputLocked()
	a.state.mu.Unlock()

	if pending != nil {
		lower := strings.ToLower(prompt)
		if lower == "y" || lower == "yes" {
			a.state.mu.Lock()
			a.state.PendingHITL = nil
			a.state.mu.Unlock()
			a.submitHITLResponse(ctx, pending, true, "")
			return false
		}
		if lower == "n" || lower == "no" {
			a.state.mu.Lock()
			a.state.PendingHITL = nil
			a.state.mu.Unlock()
			a.submitHITLResponse(ctx, pending, false, "")
			return false
		}
	}

	if strings.HasPrefix(prompt, "/") {
		return a.executeSlashCommand(ctx, prompt)
	}

	a.state.mu.Lock()
	pinnedSkill := a.state.ActiveSkill
	if pinnedSkill != "" {
		a.state.ActiveSkill = ""
	}
	a.state.mu.Unlock()

	if pinnedSkill != "" {
		a.state.AppendLog("SKILL", "Using pinned skill: "+pinnedSkill, false)
		a.submitTurn(ctx, skills.FormatDirective(pinnedSkill, prompt))
		return false
	}

	a.submitTurn(ctx, prompt)
	return false
}

func (a *TUIAdapter) insertRune(r rune) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	idx := a.state.CursorPos
	if idx < 0 {
		idx = 0
	}
	if idx > len(a.state.InputBuffer) {
		idx = len(a.state.InputBuffer)
	}
	newBuf := make([]rune, 0, len(a.state.InputBuffer)+1)
	newBuf = append(newBuf, a.state.InputBuffer[:idx]...)
	newBuf = append(newBuf, r)
	newBuf = append(newBuf, a.state.InputBuffer[idx:]...)
	a.state.InputBuffer = newBuf
	a.state.CursorPos = idx + 1
}

func (a *TUIAdapter) handleBackspace() {
	a.state.mu.Lock()
	if a.state.CursorPos > 0 && len(a.state.InputBuffer) > 0 {
		idx := a.state.CursorPos - 1
		newBuf := make([]rune, 0, len(a.state.InputBuffer)-1)
		newBuf = append(newBuf, a.state.InputBuffer[:idx]...)
		newBuf = append(newBuf, a.state.InputBuffer[idx+1:]...)
		a.state.InputBuffer = newBuf
		a.state.CursorPos = idx
	}
	a.state.mu.Unlock()
	a.updateSuggestions()
}

func (a *TUIAdapter) deleteWordBackwards() {
	a.state.mu.Lock()
	if a.state.CursorPos == 0 {
		a.state.mu.Unlock()
		return
	}
	start := a.state.CursorPos
	for start > 0 && a.state.InputBuffer[start-1] == ' ' {
		start--
	}
	for start > 0 && a.state.InputBuffer[start-1] != ' ' {
		start--
	}
	newBuf := make([]rune, 0, len(a.state.InputBuffer)-(a.state.CursorPos-start))
	newBuf = append(newBuf, a.state.InputBuffer[:start]...)
	newBuf = append(newBuf, a.state.InputBuffer[a.state.CursorPos:]...)
	a.state.InputBuffer = newBuf
	a.state.CursorPos = start
	a.state.mu.Unlock()
	a.updateSuggestions()
}

func (a *TUIAdapter) updateSuggestions() {
	a.state.mu.Lock()
	if a.state.PendingHITL != nil && a.state.PendingHITL.RequiresSecret {
		a.state.Suggestions = nil
		a.state.IsSuggestVisible = false
		a.state.SuggestNavigated = false
		a.state.mu.Unlock()
		return
	}
	matches, prefix, wordStart := a.engine.Query(a.state.InputBuffer, a.state.CursorPos)
	a.state.Suggestions = matches
	a.state.ActivePrefix = prefix
	a.state.ActiveWordStart = wordStart
	a.state.IsSuggestVisible = len(matches) > 0
	a.state.SuggestNavigated = false
	if a.state.SelectedSuggest >= len(matches) {
		a.state.SelectedSuggest = 0
	}
	a.state.mu.Unlock()
}

func (a *TUIAdapter) acceptCurrentSuggestion() {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	if !a.state.IsSuggestVisible || len(a.state.Suggestions) == 0 {
		return
	}
	selected := a.state.Suggestions[a.state.SelectedSuggest]
	start := a.state.ActiveWordStart
	end := a.state.CursorPos

	replacement := []rune(selected.Token + " ")
	newBuf := make([]rune, 0, len(a.state.InputBuffer)+len(replacement))
	newBuf = append(newBuf, a.state.InputBuffer[:start]...)
	newBuf = append(newBuf, replacement...)
	newBuf = append(newBuf, a.state.InputBuffer[end:]...)

	a.state.InputBuffer = newBuf
	a.state.CursorPos = start + len(replacement)
	a.state.IsSuggestVisible = false
	a.state.SuggestNavigated = false
}

func (a *TUIAdapter) navigateHistory(delta int) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	if len(a.state.History) == 0 {
		return
	}
	newIdx := a.state.HistoryIndex + delta
	if newIdx < 0 {
		newIdx = 0
	}
	if newIdx >= len(a.state.History) {
		a.state.HistoryIndex = len(a.state.History)
		a.state.InputBuffer = nil
		a.state.CursorPos = 0
		return
	}
	a.state.HistoryIndex = newIdx
	item := a.state.History[len(a.state.History)-1-newIdx]
	a.state.InputBuffer = []rune(item)
	a.state.CursorPos = len(a.state.InputBuffer)
}
