package workspace

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"assistant/src/tools"
)

type GmailSendDraftArgs struct {
	Account     string   `json:"account,omitempty"`
	To          string   `json:"to"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
	Attachments []string `json:"attachments,omitempty"`
}

type GmailSendDraftTool struct {
	client *GoogleClient
}

func NewGmailSendDraftTool(client *GoogleClient) *GmailSendDraftTool {
	return &GmailSendDraftTool{client: client}
}

func (t *GmailSendDraftTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "gmail_send_draft",
		Category:           "workspace",
		Description:        "Creates a new email draft in Gmail (with optional file attachments) without sending it immediately.",
		ParameterSchema:    `{"type":"object","properties":{"account":{"type":"string","description":"Complete email address of the account (e.g. 'user@example.com', 'work@company.com')"},"to":{"type":"string","description":"Recipient email address"},"subject":{"type":"string","description":"Email subject line"},"body":{"type":"string","description":"Email message body"},"attachments":{"type":"array","items":{"type":"string"},"description":"Optional list of local file paths to attach to the draft"}},"required":["to","subject","body"]}`,
		PromptUsageTip:     "Use gmail_send_draft to prepare email communications (with optional local file attachments). Drafts allow user review before dispatch.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "workspace:write",
	}
}

func (t *GmailSendDraftTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args GmailSendDraftArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments for gmail_send_draft: %v", err)), nil
	}

	if strings.TrimSpace(args.To) == "" || strings.TrimSpace(args.Subject) == "" {
		return errorToolResult("'to' and 'subject' cannot be empty"), nil
	}

	rawMsg, err := buildRFC822Message(rfc822MessageSpec{
		To:              args.To,
		Subject:         args.Subject,
		Body:            args.Body,
		AttachmentPaths: args.Attachments,
	})
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed building email draft: %v", err)), nil
	}

	respBytes, err := postGmailRawMessage(ctx, t.client, gmailRawPostSpec{
		Account:  args.Account,
		Endpoint: fmt.Sprintf("%s/users/me/drafts", t.client.gmailBaseURL()),
		Payload: map[string]any{
			"message": map[string]string{
				"raw": base64.URLEncoding.EncodeToString(rawMsg),
			},
		},
		LongTransfer: len(args.Attachments) > 0,
	})
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed to create draft: %v", err)), nil
	}

	var draftResp struct {
		ID      string `json:"id"`
		Message struct {
			ID string `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(respBytes, &draftResp)

	return &tools.ToolResult{
		Stdout:   fmt.Sprintf("Draft created successfully. Draft ID: %s, Message ID: %s", draftResp.ID, draftResp.Message.ID),
		ExitCode: 0,
		IsError:  false,
	}, nil
}
