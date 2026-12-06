package tui

import (
	"fmt"
	"strings"

	"assistant/src/gateway/watchers/gmail"
)

func (a *TUIAdapter) refreshInterceptedMails() int {
	var items []gmail.InterceptedEmail
	if provider, ok := a.daemonProvider.(InterceptedMailProvider); ok && provider != nil {
		items = provider.InterceptedEmails()
	}
	a.state.SetMailItems(items)
	return len(items)
}

func (a *TUIAdapter) openMailsPane() {
	count := a.refreshInterceptedMails()
	a.state.mu.Lock()
	a.state.ShowMailsPane = true
	a.state.MailDetailScroll = 0
	a.state.mu.Unlock()
	a.state.AppendLog("WATCHER", fmt.Sprintf("Opened intercepted mails viewer (%d item(s))", count), false)
}

func (a *TUIAdapter) toggleMailsPane() {
	a.state.mu.Lock()
	currentlyOpen := a.state.ShowMailsPane
	if currentlyOpen {
		a.state.ShowMailsPane = false
		a.state.mu.Unlock()
		return
	}
	a.state.mu.Unlock()
	a.openMailsPane()
}

func (a *TUIAdapter) moveMailSelection(delta int) {
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	if len(a.state.MailItems) == 0 {
		return
	}
	next := a.state.SelectedMail + delta
	if next < 0 {
		next = 0
	}
	if next >= len(a.state.MailItems) {
		next = len(a.state.MailItems) - 1
	}
	if next != a.state.SelectedMail {
		a.state.SelectedMail = next
		a.state.MailDetailScroll = 0
	}
}

func (a *TUIAdapter) handleMailsListCommand() {
	a.refreshInterceptedMails()
	a.state.mu.Lock()
	items := append([]gmail.InterceptedEmail(nil), a.state.MailItems...)
	a.state.mu.Unlock()

	if len(items) == 0 {
		a.state.AppendMessage(RoleSystem, "No emails intercepted yet by the Gmail watcher daemon.")
		return
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("**Intercepted Mails (%d):**\n", len(items)))
	for i, item := range items {
		ts := item.InterceptedAt
		if ts.IsZero() {
			ts = item.Date
		}
		kind := "EXT"
		if item.SelfMail {
			kind = "SELF"
		}
		subj := strings.TrimSpace(item.Subject)
		if subj == "" {
			subj = "(No Subject)"
		}
		b.WriteString(fmt.Sprintf("%d. `[%s]` `%s` **%s** — %s (`%s`)\n",
			i+1, kind, ts.Local().Format("15:04"), item.From, subj, item.Account))
	}
	b.WriteString("\nUse `/mails` or `Ctrl+E` to open the interactive mail viewer.")
	a.state.AppendMessage(RoleSystem, strings.TrimSpace(b.String()))
}
