package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"assistant/src/tools"
)

func marshalToolSuccess(v interface{}) (*tools.ToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return &tools.ToolResult{IsError: true, ExitCode: 1, Stderr: fmt.Sprintf("marshal output: %v", err)}, nil
	}
	return &tools.ToolResult{Stdout: string(b), ExitCode: 0, IsError: false}, nil
}

func toolError(msg string) *tools.ToolResult {
	return &tools.ToolResult{IsError: true, ExitCode: 1, Stderr: msg}
}

// GithubGetProfileTool fetches basic profile information for a GitHub user or the authenticated account.
type GithubGetProfileTool struct {
	client *Client
}

func NewGithubGetProfileTool(client *Client) *GithubGetProfileTool {
	return &GithubGetProfileTool{client: client}
}

func (t *GithubGetProfileTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "github_get_profile",
		Category:           "github",
		Description:        "Fetches GitHub profile details (login, name, bio, public_repos, followers, following, company, location, html_url). Defaults to the authenticated user if username is omitted.",
		ParameterSchema:    `{"type":"object","properties":{"username":{"type":"string","description":"Target GitHub username (optional; defaults to authenticated account)"}}}`,
		PromptUsageTip:     "Omit username to inspect the user's own authenticated GitHub profile.",
		Risk:               tools.RiskLow,
		RequiredCapability: "github:read",
	}
}

func (t *GithubGetProfileTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		Username string `json:"username"`
	}
	if argsJSON != "" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}

	var endpoint string
	if t.client.Token != "" && args.Username == "" {
		endpoint = "/user"
	} else {
		target := t.client.resolveUsername(ctx, args.Username)
		if target == "" {
			return toolError("no GitHub username or GITHUB_TOKEN configured"), nil
		}
		endpoint = "/users/" + url.PathEscape(target)
	}

	status, body, err := t.client.doGet(ctx, endpoint)
	if err != nil {
		return toolError(fmt.Sprintf("error fetching GitHub profile: %v", err)), nil
	}
	if status != http.StatusOK {
		return toolError(fmt.Sprintf("failed to fetch profile: status %d", status)), nil
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return toolError(fmt.Sprintf("invalid profile response: %v", err)), nil
	}

	return marshalToolSuccess(map[string]interface{}{
		"login":        raw["login"],
		"name":         raw["name"],
		"bio":          raw["bio"],
		"public_repos": raw["public_repos"],
		"followers":    raw["followers"],
		"following":    raw["following"],
		"company":      raw["company"],
		"location":     raw["location"],
		"blog":         raw["blog"],
		"html_url":     raw["html_url"],
		"created_at":   raw["created_at"],
	})
}

// GithubListReposTool lists repositories for the authenticated account (public+private) or a specified user.
type GithubListReposTool struct {
	client *Client
}

func NewGithubListReposTool(client *Client) *GithubListReposTool {
	return &GithubListReposTool{client: client}
}

func (t *GithubListReposTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "github_list_repos",
		Category:           "github",
		Description:        "Lists GitHub repositories sorted by recent update, creation, or name. Defaults to the authenticated user's public and private repositories.",
		ParameterSchema:    `{"type":"object","properties":{"username":{"type":"string","description":"Target GitHub username (optional; defaults to authenticated account)"},"sort":{"type":"string","description":"Sort order: updated, created, pushed, or full_name (default: updated)","default":"updated"},"count":{"type":"integer","description":"Maximum repositories to return (default: 5)","default":5}}}`,
		PromptUsageTip:     "Omit username to list the user's own public and private repositories.",
		Risk:               tools.RiskLow,
		RequiredCapability: "github:read",
	}
}

func (t *GithubListReposTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		Username string `json:"username"`
		Sort     string `json:"sort"`
		Count    int    `json:"count"`
	}
	if argsJSON != "" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}
	if args.Sort == "" {
		args.Sort = "updated"
	}
	if args.Count <= 0 {
		args.Count = 5
	}

	var endpoint string
	if t.client.Token != "" && args.Username == "" {
		endpoint = fmt.Sprintf("/user/repos?sort=%s&per_page=%d", url.QueryEscape(args.Sort), args.Count)
	} else {
		target := t.client.resolveUsername(ctx, args.Username)
		if target == "" {
			return toolError("no GitHub username or GITHUB_TOKEN configured"), nil
		}
		endpoint = fmt.Sprintf("/users/%s/repos?sort=%s&per_page=%d", url.PathEscape(target), url.QueryEscape(args.Sort), args.Count)
	}

	status, body, err := t.client.doGet(ctx, endpoint)
	if err != nil {
		return toolError(fmt.Sprintf("error listing repositories: %v", err)), nil
	}
	if status != http.StatusOK {
		return toolError(fmt.Sprintf("failed to fetch repositories: status %d", status)), nil
	}

	var rawRepos []map[string]interface{}
	if err := json.Unmarshal(body, &rawRepos); err != nil {
		return toolError(fmt.Sprintf("invalid repositories response: %v", err)), nil
	}

	repos := make([]map[string]interface{}, 0, len(rawRepos))
	for _, r := range rawRepos {
		repos = append(repos, map[string]interface{}{
			"name":        r["name"],
			"full_name":   r["full_name"],
			"private":     r["private"],
			"description": r["description"],
			"html_url":    r["html_url"],
			"stars":       r["stargazers_count"],
			"language":    r["language"],
			"forks":       r["forks_count"],
			"updated_at":  r["updated_at"],
		})
	}
	return marshalToolSuccess(repos)
}

// GithubGetRecentActivityTool retrieves recent GitHub activity events (including private events when authenticated).
type GithubGetRecentActivityTool struct {
	client *Client
}

func NewGithubGetRecentActivityTool(client *Client) *GithubGetRecentActivityTool {
	return &GithubGetRecentActivityTool{client: client}
}

func (t *GithubGetRecentActivityTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "github_get_recent_activity",
		Category:           "github",
		Description:        "Retrieves recent GitHub activity events (pushes, issues, PRs, stars, repo creations), including private activity when authenticated.",
		ParameterSchema:    `{"type":"object","properties":{"username":{"type":"string","description":"Target GitHub username (optional; defaults to authenticated account)"},"count":{"type":"integer","description":"Maximum events to return (default: 5)","default":5},"include_private":{"type":"boolean","description":"Include private events if authenticated (default: true)","default":true}}}`,
		PromptUsageTip:     "Use include_private=true (default) for the authenticated user's full activity.",
		Risk:               tools.RiskLow,
		RequiredCapability: "github:read",
	}
}

func (t *GithubGetRecentActivityTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	args := struct {
		Username       string `json:"username"`
		Count          int    `json:"count"`
		IncludePrivate *bool  `json:"include_private"`
	}{Count: 5}
	if argsJSON != "" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}
	if args.Count <= 0 {
		args.Count = 5
	}
	includePrivate := true
	if args.IncludePrivate != nil {
		includePrivate = *args.IncludePrivate
	}

	target := t.client.resolveUsername(ctx, args.Username)
	if target == "" {
		return toolError("no GitHub username or GITHUB_TOKEN configured"), nil
	}

	suffix := "events/public"
	if includePrivate && t.client.Token != "" {
		suffix = "events"
	}
	endpoint := fmt.Sprintf("/users/%s/%s?per_page=%d", url.PathEscape(target), suffix, args.Count)

	status, body, err := t.client.doGet(ctx, endpoint)
	if err != nil {
		return toolError(fmt.Sprintf("error fetching GitHub activity: %v", err)), nil
	}
	if status != http.StatusOK {
		return toolError(fmt.Sprintf("failed to fetch activity: status %d", status)), nil
	}

	var events []map[string]interface{}
	if err := json.Unmarshal(body, &events); err != nil {
		return toolError(fmt.Sprintf("invalid activity response: %v", err)), nil
	}

	result := make([]map[string]interface{}, 0, len(events))
	for _, ev := range events {
		evType, _ := ev["type"].(string)
		repoMap, _ := ev["repo"].(map[string]interface{})
		repoName, _ := repoMap["name"].(string)
		payload, _ := ev["payload"].(map[string]interface{})
		result = append(result, map[string]interface{}{
			"event_type": evType,
			"repo":       repoName,
			"summary":    summarizeEvent(evType, repoName, payload),
			"created_at": ev["created_at"],
		})
	}
	return marshalToolSuccess(result)
}

// GithubAuthStatusTool verifies whether GitHub authorization is active and reports account/scope details.
type GithubAuthStatusTool struct {
	client *Client
}

func NewGithubAuthStatusTool(client *Client) *GithubAuthStatusTool {
	return &GithubAuthStatusTool{client: client}
}

func (t *GithubAuthStatusTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "github_auth_status",
		Category:           "github",
		Description:        "Checks whether GitHub authorization is active and valid, reporting the authenticated login, token source (env or gh_cli), and granted OAuth scopes.",
		ParameterSchema:    `{"type":"object","properties":{}}`,
		PromptUsageTip:     "Call when troubleshooting GitHub authentication or verifying which account and scopes are active.",
		Risk:               tools.RiskLow,
		RequiredCapability: "github:read",
	}
}

func (t *GithubAuthStatusTool) Execute(ctx context.Context, _ string) (*tools.ToolResult, error) {
	if t.client.Token == "" {
		return marshalToolSuccess(map[string]interface{}{
			"authenticated": false,
			"token_source":  t.client.TokenSource,
			"message":       "GitHub CLI is not authenticated. Run `gh auth login` to authorize.",
		})
	}

	status, body, headers, err := t.client.doGetWithHeaders(ctx, "/user")
	if err != nil {
		return toolError(fmt.Sprintf("error verifying GitHub authorization: %v", err)), nil
	}
	if status != http.StatusOK {
		return marshalToolSuccess(map[string]interface{}{
			"authenticated": false,
			"status":        status,
			"token_source":  t.client.TokenSource,
			"message":       "GitHub CLI token is invalid or expired. Run `gh auth login` to re-authorize.",
		})
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return toolError(fmt.Sprintf("invalid auth verification response: %v", err)), nil
	}

	return marshalToolSuccess(map[string]interface{}{
		"authenticated": true,
		"login":         raw["login"],
		"name":          raw["name"],
		"token_source":  t.client.TokenSource,
		"scopes":        headers.Get("X-OAuth-Scopes"),
	})
}

func summarizeEvent(evType, repoName string, payload map[string]interface{}) string {
	switch evType {
	case "PushEvent":
		commits, _ := payload["commits"].([]interface{})
		msg := "No message"
		if len(commits) > 0 {
			if first, ok := commits[0].(map[string]interface{}); ok {
				if m, ok := first["message"].(string); ok && m != "" {
					msg = m
				}
			}
		}
		return fmt.Sprintf("Pushed %d commit(s): '%s'", len(commits), msg)
	case "IssuesEvent":
		action, _ := payload["action"].(string)
		issue, _ := payload["issue"].(map[string]interface{})
		return fmt.Sprintf("%s issue #%v: '%v'", action, issue["number"], issue["title"])
	case "PullRequestEvent":
		action, _ := payload["action"].(string)
		pr, _ := payload["pull_request"].(map[string]interface{})
		return fmt.Sprintf("%s PR #%v: '%v'", action, payload["number"], pr["title"])
	case "CreateEvent":
		refType, _ := payload["ref_type"].(string)
		ref, _ := payload["ref"].(string)
		if ref == "" {
			ref = repoName
		}
		return fmt.Sprintf("Created %s '%s'", refType, ref)
	case "WatchEvent":
		return fmt.Sprintf("Starred repository %s", repoName)
	default:
		return fmt.Sprintf("Performed %s", evType)
	}
}
