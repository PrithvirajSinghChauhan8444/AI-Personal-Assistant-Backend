package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"assistant/src/tools"
)

const (
	defaultGmailListLimit = 10
	maxGmailListLimit     = 50
)

type GmailListArgs struct {
	Account string `json:"account,omitempty"`
	Query   string `json:"query,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

type GmailMessageItem struct {
	ID      string `json:"id"`
	Snippet string `json:"snippet"`
	Subject string `json:"subject"`
	From    string `json:"from"`
	Date    string `json:"date"`
}

type GmailListTool struct {
	client *GoogleClient
}

func NewGmailListTool(client *GoogleClient) *GmailListTool {
	return &GmailListTool{client: client}
}

func (t *GmailListTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "gmail_list",
		Category:           "workspace",
		Description:        "Lists recent emails matching query via Google Workspace OAuth client.",
		ParameterSchema:    `{"type":"object","properties":{"account":{"type":"string","description":"Complete email address of the account (e.g. 'user@example.com', 'work@company.com')"},"query":{"type":"string","description":"Gmail search query (e.g. 'is:unread', 'from:github', default: 'in:inbox')"},"limit":{"type":"integer","description":"Maximum emails to retrieve (default: 10)"}}}`,
		PromptUsageTip:     "Use gmail_list to check incoming mail, search for notifications, or locate message IDs for gmail_read.",
		Risk:               tools.RiskLow,
		RequiredCapability: "workspace:read",
	}
}

func (t *GmailListTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args GmailListArgs
	if argsJSON != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return errorToolResult(fmt.Sprintf("invalid arguments for gmail_list: %v", err)), nil
		}
	}

	query := args.Query
	if query == "" {
		query = "in:inbox"
	}
	limit := clampPageLimit(args.Limit, defaultGmailListLimit, maxGmailListLimit)

	listURL := fmt.Sprintf("%s/users/me/messages?q=%s&maxResults=%d",
		t.client.gmailBaseURL(), url.QueryEscape(query), limit)

	resp, err := t.client.DoAuthorizedRequest(ctx, args.Account, http.MethodGet, listURL, nil)
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed to query Gmail API: %v", err)), nil
	}
	defer resp.Body.Close()

	var listData struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := decodeJSONResponse(resp, "Gmail", &listData); err != nil {
		return errorToolResult(err.Error()), nil
	}

	if len(listData.Messages) == 0 {
		return &tools.ToolResult{Stdout: fmt.Sprintf("No messages found matching query: %s", query)}, nil
	}

	items := fetchGmailMetadataSummaries(ctx, t.client, args.Account, listData.Messages)
	return jsonToolResult(items)
}
