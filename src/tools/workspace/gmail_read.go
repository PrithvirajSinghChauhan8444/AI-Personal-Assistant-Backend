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

// GmailReadArgs defines input parameters for gmail_read.
type GmailReadArgs struct {
	Account   string `json:"account,omitempty"`
	MessageID string `json:"message_id"`
}

// GmailAttachmentInfo describes an attachment discovered inside a Gmail message.
type GmailAttachmentInfo struct {
	AttachmentID string `json:"attachment_id"`
	Filename     string `json:"filename"`
	MimeType     string `json:"mime_type"`
	Size         int64  `json:"size"`
	SizeHuman    string `json:"size_human"`
}

// GmailReadResult represents parsed headers, body, and attachments of an email.
type GmailReadResult struct {
	ID          string                `json:"id"`
	Subject     string                `json:"subject"`
	From        string                `json:"from"`
	To          string                `json:"to"`
	Date        string                `json:"date"`
	Body        string                `json:"body"`
	Attachments []GmailAttachmentInfo `json:"attachments,omitempty"`
}

type gmailMessagePart struct {
	PartID   string `json:"partId"`
	MimeType string `json:"mimeType"`
	Filename string `json:"filename"`
	Headers  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"headers"`
	Body struct {
		AttachmentID string `json:"attachmentId"`
		Size         int64  `json:"size"`
		Data         string `json:"data"`
	} `json:"body"`
	Parts []gmailMessagePart `json:"parts"`
}

type gmailMessageDetail struct {
	ID      string           `json:"id"`
	Payload gmailMessagePart `json:"payload"`
}

type GmailReadTool struct {
	client *GoogleClient
}

func NewGmailReadTool(client *GoogleClient) *GmailReadTool {
	return &GmailReadTool{client: client}
}

func (t *GmailReadTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "gmail_read",
		Category:           "workspace",
		Description:        "Reads full email headers, decoded body content, and attachment metadata for a specific message ID.",
		ParameterSchema:    `{"type":"object","properties":{"account":{"type":"string","description":"Complete email address of the account (e.g. 'user@example.com', 'work@company.com')"},"message_id":{"type":"string","description":"Gmail message ID returned from gmail_list"}},"required":["message_id"]}`,
		PromptUsageTip:     "Use gmail_read after obtaining message IDs from gmail_list to review full email content and discover attachment_id values for gmail_download_attachment.",
		Risk:               tools.RiskLow,
		RequiredCapability: "workspace:read",
	}
}

func (t *GmailReadTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args GmailReadArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments for gmail_read: %v", err)), nil
	}

	if strings.TrimSpace(args.MessageID) == "" {
		return errorToolResult("message_id cannot be empty"), nil
	}

	detail, err := fetchGmailMessageDetail(ctx, t.client, args.Account, args.MessageID)
	if err != nil {
		return errorToolResult(err.Error()), nil
	}

	result := buildGmailReadResult(detail)
	return jsonToolResult(result)
}

func buildGmailReadResult(detail *gmailMessageDetail) GmailReadResult {
	result := GmailReadResult{ID: detail.ID}
	for _, h := range detail.Payload.Headers {
		switch strings.ToLower(h.Name) {
		case "subject":
			result.Subject = h.Value
		case "from":
			result.From = h.Value
		case "to":
			result.To = h.Value
		case "date":
			result.Date = h.Value
		}
	}

	plainBody, htmlBody, attachments := walkGmailPayload(detail.Payload)
	if plainBody != "" {
		result.Body = plainBody
	} else if htmlBody != "" {
		result.Body = htmlBody
	} else {
		result.Body = "(empty message body)"
	}
	result.Attachments = attachments
	return result
}

func fetchGmailMessageDetail(ctx context.Context, client *GoogleClient, account, messageID string) (*gmailMessageDetail, error) {
	endpoint := fmt.Sprintf("%s/users/me/messages/%s?format=full", client.gmailBaseURL(), url.PathEscape(strings.TrimSpace(messageID)))
	resp, err := client.DoAuthorizedRequest(ctx, account, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch message: %w", err)
	}
	defer resp.Body.Close()

	var detail gmailMessageDetail
	if err := decodeJSONResponse(resp, "Gmail", &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func walkGmailPayload(part gmailMessagePart) (plainBody string, htmlBody string, attachments []GmailAttachmentInfo) {
	return walkGmailPayloadNode(part, "root")
}

func resolvePartKey(part gmailMessagePart, fallbackPath string) string {
	if part.PartID != "" {
		return part.PartID
	}
	return fallbackPath
}

func walkGmailPayloadNode(part gmailMessagePart, fallbackPath string) (plainBody string, htmlBody string, attachments []GmailAttachmentInfo) {
	partKey := resolvePartKey(part, fallbackPath)
	if part.Body.AttachmentID != "" || (part.Filename != "" && part.Body.Data != "") {
		name := part.Filename
		if name == "" {
			name = fmt.Sprintf("attachment_%s", partKey)
		}
		attID := part.Body.AttachmentID
		if attID == "" {
			attID = "inline:" + partKey
		}
		attachments = append(attachments, GmailAttachmentInfo{
			AttachmentID: attID,
			Filename:     name,
			MimeType:     part.MimeType,
			Size:         part.Body.Size,
			SizeHuman:    formatByteSize(part.Body.Size),
		})
	}

	// Only treat inline data as the email body when the MIME part is not a named attachment.
	if part.Body.Data != "" && part.Body.AttachmentID == "" && part.Filename == "" {
		mimeLower := strings.ToLower(part.MimeType)
		if decoded, err := decodeBase64URL(part.Body.Data); err == nil {
			switch {
			case mimeLower == "text/plain" || mimeLower == "":
				if plainBody == "" {
					plainBody = string(decoded)
				}
			case mimeLower == "text/html":
				if htmlBody == "" {
					htmlBody = string(decoded)
				}
			}
		}
	}

	for idx, child := range part.Parts {
		childPath := fmt.Sprintf("%s.%d", fallbackPath, idx)
		cp, ch, ca := walkGmailPayloadNode(child, childPath)
		if plainBody == "" && cp != "" {
			plainBody = cp
		}
		if htmlBody == "" && ch != "" {
			htmlBody = ch
		}
		attachments = append(attachments, ca...)
	}
	return plainBody, htmlBody, attachments
}

func decodeBase64URL(encoded string) ([]byte, error) {
	s := strings.ReplaceAll(encoded, "-", "+")
	s = strings.ReplaceAll(s, "_", "/")
	switch len(s) % 4 {
	case 2:
		s += "=="
	case 3:
		s += "="
	}
	return base64.StdEncoding.DecodeString(s)
}
