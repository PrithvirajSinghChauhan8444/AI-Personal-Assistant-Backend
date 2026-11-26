package telegram

import (
	"context"
	"fmt"
	"html"
	"strings"

	"assistant/src/tools/workspace"
)

// TelegramSessionAuthHandler delivers Google OAuth authentication links directly to the user's
// active Telegram chat session with clickable buttons and URL previews.
type TelegramSessionAuthHandler struct {
	client BotClient
	chatID int64
}

// NewTelegramSessionAuthHandler constructs a session-scoped Telegram auth notification handler.
func NewTelegramSessionAuthHandler(client BotClient, chatID int64) *TelegramSessionAuthHandler {
	return &TelegramSessionAuthHandler{
		client: client,
		chatID: chatID,
	}
}

// OnAuthRequired sends a rich message to Telegram containing the direct authorization link
// and an inline button to open the Google login screen in browser.
func (h *TelegramSessionAuthHandler) OnAuthRequired(ctx context.Context, notif workspace.AuthNotification) error {
	if h == nil || h.client == nil {
		return fmt.Errorf("telegram auth handler not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	text := FormatAuthRequiredHTML(notif)
	markup := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{
					Text: "🔐 Open Google Login Link",
					URL:  notif.AuthURL,
				},
			},
		},
	}

	_, err := h.client.SendMessageWithMarkup(ctx, h.chatID, text, markup)
	return err
}

// OnAuthSuccess informs the Telegram chat that authentication succeeded and the task is resuming.
func (h *TelegramSessionAuthHandler) OnAuthSuccess(ctx context.Context, account string) error {
	if h == nil || h.client == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	acctText := account
	if acctText == "" || acctText == "auto" {
		acctText = "Google Workspace"
	}

	msg := fmt.Sprintf("✅ <b>Google Authentication Successful!</b>\n"+
		"Account <code>%s</code> authorized and active. Resuming task...", html.EscapeString(acctText))
	_, err := h.client.SendMessage(ctx, h.chatID, msg)
	return err
}

// OnAuthFailed informs the Telegram chat that authentication failed or was cancelled.
func (h *TelegramSessionAuthHandler) OnAuthFailed(ctx context.Context, account string, err error) error {
	if h == nil || h.client == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	errStr := "unknown error"
	if err != nil {
		errStr = err.Error()
	}

	msg := fmt.Sprintf("❌ <b>Google Authentication Incomplete</b>\n"+
		"• <b>Account:</b> <code>%s</code>\n"+
		"• <b>Reason:</b> %s",
		html.EscapeString(account), html.EscapeString(errStr))
	_, sendErr := h.client.SendMessage(ctx, h.chatID, msg)
	return sendErr
}

// FormatAuthRequiredHTML renders an authorization prompt for Telegram.
func FormatAuthRequiredHTML(notif workspace.AuthNotification) string {
	var sb strings.Builder
	sb.WriteString("🔐 <b>Google Workspace Authorization Required</b>\n")
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	if notif.Account != "" && notif.Account != "auto" {
		sb.WriteString(fmt.Sprintf("• <b>Account:</b> <code>%s</code>\n", html.EscapeString(notif.Account)))
	}
	sb.WriteString("• <b>Status:</b> ⏳ Waiting for approval (up to 3 minutes)...\n\n")
	sb.WriteString("Please open the authorization link below to sign in and grant access:\n\n")
	sb.WriteString(fmt.Sprintf("👉 <a href=\"%s\"><b>Sign In with Google</b></a>\n\n", notif.AuthURL))
	sb.WriteString("<b>Direct Authorization Link:</b>\n")
	sb.WriteString(fmt.Sprintf("<code>%s</code>\n\n", html.EscapeString(notif.AuthURL)))
	sb.WriteString("💡 <i>Click the button or link above to authorize in your browser. If using Telegram on mobile and the redirect cannot reach localhost, copy the redirected address from your phone's browser and send it here!</i>")
	return sb.String()
}
