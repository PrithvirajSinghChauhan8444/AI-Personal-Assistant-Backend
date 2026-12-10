package workspace

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"assistant/src/tools"
)

const (
	defaultUnreadLimit = 5
	maxUnreadLimit     = 25
)

// GmailReplyArgs defines parameters to reply to an email thread.
type GmailReplyArgs struct {
	Account     string   `json:"account,omitempty"`
	MessageID   string   `json:"message_id"`
	Body        string   `json:"body"`
	Attachments []string `json:"attachments,omitempty"`
}

// GmailCheckUnreadArgs defines parameters to query unread emails.
type GmailCheckUnreadArgs struct {
	Account string `json:"account,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

// GmailSendArgs defines parameters to dispatch an email immediately.
type GmailSendArgs struct {
	Account     string   `json:"account,omitempty"`
	To          string   `json:"to"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
	Attachments []string `json:"attachments,omitempty"`
}

type originalEmailMeta struct {
	ThreadID  string
	From      string
	Subject   string
	MessageID string
}

// GmailReplyTool replies to an existing email thread.
type GmailReplyTool struct {
	client *GoogleClient
}

func NewGmailReplyTool(client *GoogleClient) *GmailReplyTool {
	return &GmailReplyTool{client: client}
}

func (t *GmailReplyTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "gmail_reply",
		Category:    "workspace",
		Description: "Replies directly to an existing email thread (with optional file attachments), preserving In-Reply-To, References, and Thread ID.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com', 'work@company.com')"},
				"message_id": {"type": "string", "description": "Original Gmail message ID to reply to"},
				"body": {"type": "string", "description": "Reply email body content"},
				"attachments": {"type": "array", "items": {"type": "string"}, "description": "Optional list of local file paths to attach"}
			},
			"required": ["message_id", "body"]
		}`,
		PromptUsageTip:     "Use gmail_reply when responding to an email thread. Prefer drafting first unless direct reply is instructed.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "workspace:write",
	}
}

func (t *GmailReplyTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args GmailReplyArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments: %v", err)), nil
	}

	if strings.TrimSpace(args.MessageID) == "" || strings.TrimSpace(args.Body) == "" {
		return errorToolResult("'message_id' and 'body' are required"), nil
	}

	origMeta, err := fetchOriginalEmailMeta(ctx, t.client, args.Account, args.MessageID)
	if err != nil {
		return errorToolResult(err.Error()), nil
	}

	rawMsg, err := buildReplyRFC822(origMeta, args.Body, args.Attachments)
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed building reply email: %v", err)), nil
	}

	respBody, err := postGmailRawMessage(ctx, t.client, gmailRawPostSpec{
		Account:  args.Account,
		Endpoint: fmt.Sprintf("%s/users/me/messages/send", t.client.gmailBaseURL()),
		Payload: map[string]string{
			"raw":      base64.URLEncoding.EncodeToString(rawMsg),
			"threadId": origMeta.ThreadID,
		},
		LongTransfer: len(args.Attachments) > 0,
	})
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed to send reply: %v", err)), nil
	}
	return &tools.ToolResult{Stdout: fmt.Sprintf("Successfully replied to thread %s: %s", origMeta.ThreadID, string(respBody))}, nil
}

func fetchOriginalEmailMeta(ctx context.Context, client *GoogleClient, account, messageID string) (*originalEmailMeta, error) {
	metaEndpoint := fmt.Sprintf(
		"%s/users/me/messages/%s?format=metadata&metadataHeaders=From&metadataHeaders=Subject&metadataHeaders=Message-ID",
		client.gmailBaseURL(),
		url.PathEscape(strings.TrimSpace(messageID)),
	)
	metaResp, err := client.DoAuthorizedRequest(ctx, account, http.MethodGet, metaEndpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch original email metadata: %w", err)
	}
	defer metaResp.Body.Close()

	var origMsg struct {
		ThreadID string `json:"threadId"`
		Payload  struct {
			Headers []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"headers"`
		} `json:"payload"`
	}
	if err := decodeJSONResponse(metaResp, "Gmail", &origMsg); err != nil {
		return nil, err
	}

	meta := &originalEmailMeta{ThreadID: origMsg.ThreadID}
	for _, h := range origMsg.Payload.Headers {
		switch strings.ToLower(h.Name) {
		case "from":
			meta.From = h.Value
		case "subject":
			meta.Subject = h.Value
		case "message-id":
			meta.MessageID = h.Value
		}
	}
	if strings.TrimSpace(meta.From) == "" {
		return nil, fmt.Errorf("unable to determine sender from original message")
	}
	return meta, nil
}

func buildReplyRFC822(orig *originalEmailMeta, body string, attachments []string) ([]byte, error) {
	subject := strings.TrimSpace(orig.Subject)
	if !strings.HasPrefix(strings.ToLower(subject), "re:") {
		subject = "Re: " + subject
	}
	extraHeaders := map[string]string{}
	if orig.MessageID != "" {
		extraHeaders["In-Reply-To"] = orig.MessageID
		extraHeaders["References"] = orig.MessageID
	}
	return buildRFC822Message(rfc822MessageSpec{
		To:              orig.From,
		Subject:         subject,
		Body:            body,
		ExtraHeaders:    extraHeaders,
		AttachmentPaths: attachments,
	})
}

// GmailCheckUnreadTool scans for unread emails and returns summaries.
type GmailCheckUnreadTool struct {
	client *GoogleClient
}

func NewGmailCheckUnreadTool(client *GoogleClient) *GmailCheckUnreadTool {
	return &GmailCheckUnreadTool{client: client}
}

func (t *GmailCheckUnreadTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "gmail_check_unread",
		Category:    "workspace",
		Description: "Fetches count and headers of unread emails.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com', 'work@company.com')"},
				"limit": {"type": "integer", "description": "Maximum unread emails to retrieve (default: 5)"}
			}
		}`,
		PromptUsageTip:     "Use gmail_check_unread during briefings or proactive notifications to triage incoming mail.",
		Risk:               tools.RiskLow,
		RequiredCapability: "workspace:read",
	}
}

func (t *GmailCheckUnreadTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args GmailCheckUnreadArgs
	if argsJSON != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return errorToolResult(fmt.Sprintf("invalid arguments: %v", err)), nil
		}
	}

	limit := clampPageLimit(args.Limit, defaultUnreadLimit, maxUnreadLimit)
	listURL := fmt.Sprintf("%s/users/me/messages?q=is:unread&maxResults=%d", t.client.gmailBaseURL(), limit)
	resp, err := t.client.DoAuthorizedRequest(ctx, args.Account, http.MethodGet, listURL, nil)
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed to check unread emails: %v", err)), nil
	}
	defer resp.Body.Close()

	var listData struct {
		ResultSizeEstimate int `json:"resultSizeEstimate"`
		Messages           []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := decodeJSONResponse(resp, "Gmail", &listData); err != nil {
		return errorToolResult(err.Error()), nil
	}

	if len(listData.Messages) == 0 {
		return &tools.ToolResult{Stdout: "No unread emails found."}, nil
	}

	summaries := fetchGmailMetadataSummaries(ctx, t.client, args.Account, listData.Messages)
	return jsonToolResult(map[string]any{
		"unread_count": len(listData.Messages),
		"messages":     summaries,
	})
}

func fetchGmailMetadataSummaries(
	ctx context.Context,
	client *GoogleClient,
	account string,
	msgs []struct{ ID string `json:"id"` },
) []GmailMessageItem {
	summaries := make([]GmailMessageItem, 0, len(msgs))
	for _, m := range msgs {
		msgURL := fmt.Sprintf(
			"%s/users/me/messages/%s?format=metadata&metadataHeaders=Subject&metadataHeaders=From&metadataHeaders=Date",
			client.gmailBaseURL(),
			url.PathEscape(m.ID),
		)
		resp, err := client.DoAuthorizedRequest(ctx, account, http.MethodGet, msgURL, nil)
		if err != nil {
			continue
		}

		var detail struct {
			ID      string `json:"id"`
			Snippet string `json:"snippet"`
			Payload struct {
				Headers []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"headers"`
			} `json:"payload"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&detail); err == nil {
			item := GmailMessageItem{ID: detail.ID, Snippet: detail.Snippet}
			for _, h := range detail.Payload.Headers {
				switch strings.ToLower(h.Name) {
				case "subject":
					item.Subject = h.Value
				case "from":
					item.From = h.Value
				case "date":
					item.Date = h.Value
				}
			}
			summaries = append(summaries, item)
		}
		resp.Body.Close()
	}
	return summaries
}

// GmailSendTool sends an email directly without drafting.
type GmailSendTool struct {
	client *GoogleClient
}

func NewGmailSendTool(client *GoogleClient) *GmailSendTool {
	return &GmailSendTool{client: client}
}

func (t *GmailSendTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "gmail_send",
		Category:    "workspace",
		Description: "Dispatches an email directly to a recipient (with optional file attachments). Requires high authorization.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the account (e.g. 'user@example.com', 'work@company.com')"},
				"to": {"type": "string", "description": "Recipient email address"},
				"subject": {"type": "string", "description": "Email subject"},
				"body": {"type": "string", "description": "Email body content"},
				"attachments": {"type": "array", "items": {"type": "string"}, "description": "Optional list of local file paths to attach"}
			},
			"required": ["to", "subject", "body"]
		}`,
		PromptUsageTip:     "Use gmail_send only when direct sending without a draft is explicitly authorized.",
		Risk:               tools.RiskHigh,
		RequiredCapability: "workspace:write",
	}
}

func (t *GmailSendTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args GmailSendArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments: %v", err)), nil
	}

	if strings.TrimSpace(args.To) == "" || strings.TrimSpace(args.Subject) == "" || strings.TrimSpace(args.Body) == "" {
		return errorToolResult("'to', 'subject', and 'body' are all required"), nil
	}

	rawMsg, err := buildRFC822Message(rfc822MessageSpec{
		To:              args.To,
		Subject:         args.Subject,
		Body:            args.Body,
		AttachmentPaths: args.Attachments,
	})
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed building email: %v", err)), nil
	}

	respBody, err := postGmailRawMessage(ctx, t.client, gmailRawPostSpec{
		Account:  args.Account,
		Endpoint: fmt.Sprintf("%s/users/me/messages/send", t.client.gmailBaseURL()),
		Payload: map[string]string{
			"raw": base64.URLEncoding.EncodeToString(rawMsg),
		},
		LongTransfer: len(args.Attachments) > 0,
	})
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed to send email: %v", err)), nil
	}

	return &tools.ToolResult{Stdout: fmt.Sprintf("Email sent successfully: %s", string(respBody))}, nil
}
