package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"unicode/utf8"

	"assistant/src/tools"
)

// GithubListCommitsTool lists recent commits for a GitHub repository with local git fallback.
type GithubListCommitsTool struct {
	client *Client
}

func NewGithubListCommitsTool(client *Client) *GithubListCommitsTool {
	return &GithubListCommitsTool{client: client}
}

func (t *GithubListCommitsTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "github_list_commits",
		Category:           "github",
		Description:        "Lists recent commits for a GitHub repository (supports optional branch and local git fallback).",
		ParameterSchema:    `{"type":"object","properties":{"repo_name":{"type":"string","description":"Repository name (e.g. 'my-app' or 'owner/my-app')"},"username":{"type":"string","description":"Repository owner/username (optional)"},"branch":{"type":"string","description":"Branch name or SHA (optional)"},"count":{"type":"integer","description":"Maximum commits to return (default: 5)","default":5}},"required":["repo_name"]}`,
		PromptUsageTip:     "Specify repo_name; omit username to target your own repository.",
		Risk:               tools.RiskLow,
		RequiredCapability: "github:read",
	}
}

func (t *GithubListCommitsTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		RepoName string `json:"repo_name"`
		Username string `json:"username"`
		Branch   string `json:"branch"`
		Count    int    `json:"count"`
	}
	if argsJSON != "" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}
	if strings.TrimSpace(args.RepoName) == "" {
		return toolError("repo_name is required"), nil
	}
	if args.Count <= 0 {
		args.Count = 5
	}

	owner, repo := t.client.resolveOwnerAndRepo(ctx, args.Username, args.RepoName)
	isLocal := t.client.isLocalRepo(ctx, repo)
	if owner == "" {
		if isLocal {
			return t.localCommits(ctx, args.Branch, args.Count)
		}
		return toolError("no GitHub username/owner or GITHUB_TOKEN configured"), nil
	}

	endpoint := fmt.Sprintf("/repos/%s/%s/commits?per_page=%d", url.PathEscape(owner), url.PathEscape(repo), args.Count)
	if args.Branch != "" {
		endpoint += "&sha=" + url.QueryEscape(args.Branch)
	}

	status, body, err := t.client.doGet(ctx, endpoint)
	if err != nil || status != http.StatusOK {
		if isLocal {
			if res, localErr := t.localCommits(ctx, args.Branch, args.Count); localErr == nil && !res.IsError {
				return res, nil
			}
		}
		if err != nil {
			return toolError(fmt.Sprintf("error fetching commits: %v", err)), nil
		}
		return toolError(fmt.Sprintf("failed to fetch commits: status %d - %s", status, string(body))), nil
	}

	var commits []map[string]interface{}
	if err := json.Unmarshal(body, &commits); err != nil {
		return toolError(fmt.Sprintf("invalid commits response: %v", err)), nil
	}

	result := make([]map[string]interface{}, 0, len(commits))
	for _, c := range commits {
		sha, _ := c["sha"].(string)
		if len(sha) > 7 {
			sha = sha[:7]
		}
		commitObj, _ := c["commit"].(map[string]interface{})
		authorObj, _ := commitObj["author"].(map[string]interface{})
		result = append(result, map[string]interface{}{
			"sha":      sha,
			"author":   authorObj["name"],
			"date":     authorObj["date"],
			"message":  commitObj["message"],
			"html_url": c["html_url"],
		})
	}
	return marshalToolSuccess(result)
}

func (t *GithubListCommitsTool) localCommits(ctx context.Context, branch string, count int) (*tools.ToolResult, error) {
	target := branch
	if target == "" {
		target = "HEAD"
	}
	dir := t.client.RepoDir
	if dir == "" {
		dir = "."
	}
	cmd := exec.CommandContext(ctx, "git", "log", target, "-n", fmt.Sprintf("%d", count), "--format=%H|%an|%ad|%s")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return toolError(fmt.Sprintf("failed to read local git commits: %v", err)), nil
	}

	var result []map[string]interface{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 4 {
			continue
		}
		sha := parts[0]
		if len(sha) > 7 {
			sha = sha[:7]
		}
		result = append(result, map[string]interface{}{
			"sha":      sha,
			"author":   parts[1],
			"date":     parts[2],
			"message":  parts[3],
			"html_url": fmt.Sprintf("Local repository (branch: %s)", target),
		})
	}
	return marshalToolSuccess(result)
}

// GithubListBranchesTool lists branches for a GitHub repository with local git merge/fallback.
type GithubListBranchesTool struct {
	client *Client
}

func NewGithubListBranchesTool(client *Client) *GithubListBranchesTool {
	return &GithubListBranchesTool{client: client}
}

func (t *GithubListBranchesTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "github_list_branches",
		Category:           "github",
		Description:        "Lists all branches for a GitHub repository (merges or falls back to local branches when matching the current workspace repo).",
		ParameterSchema:    `{"type":"object","properties":{"repo_name":{"type":"string","description":"Repository name (e.g. 'my-app' or 'owner/my-app')"},"username":{"type":"string","description":"Repository owner/username (optional)"}},"required":["repo_name"]}`,
		PromptUsageTip:     "Specify repo_name; omit username for your own repository.",
		Risk:               tools.RiskLow,
		RequiredCapability: "github:read",
	}
}

func (t *GithubListBranchesTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		RepoName string `json:"repo_name"`
		Username string `json:"username"`
	}
	if argsJSON != "" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}
	if strings.TrimSpace(args.RepoName) == "" {
		return toolError("repo_name is required"), nil
	}

	owner, repo := t.client.resolveOwnerAndRepo(ctx, args.Username, args.RepoName)
	isLocal := t.client.isLocalRepo(ctx, repo)
	if owner == "" {
		if isLocal {
			return marshalToolSuccess(t.localBranches(ctx))
		}
		return toolError("no GitHub username/owner or GITHUB_TOKEN configured"), nil
	}

	endpoint := fmt.Sprintf("/repos/%s/%s/branches", url.PathEscape(owner), url.PathEscape(repo))
	status, body, err := t.client.doGet(ctx, endpoint)
	if err != nil || status != http.StatusOK {
		if isLocal {
			if branches := t.localBranches(ctx); len(branches) > 0 {
				return marshalToolSuccess(branches)
			}
		}
		if err != nil {
			return toolError(fmt.Sprintf("error fetching branches: %v", err)), nil
		}
		return toolError(fmt.Sprintf("failed to fetch branches: status %d", status)), nil
	}

	var rawBranches []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &rawBranches); err != nil {
		return toolError(fmt.Sprintf("invalid branches response: %v", err)), nil
	}

	seen := make(map[string]bool)
	var names []string
	for _, b := range rawBranches {
		if b.Name != "" && !seen[b.Name] {
			seen[b.Name] = true
			names = append(names, b.Name)
		}
	}
	if isLocal {
		for _, lb := range t.localBranches(ctx) {
			if !seen[lb] {
				seen[lb] = true
				names = append(names, lb)
			}
		}
	}
	return marshalToolSuccess(names)
}

func (t *GithubListBranchesTool) localBranches(ctx context.Context) []string {
	dir := t.client.RepoDir
	if dir == "" {
		dir = "."
	}
	cmd := exec.CommandContext(ctx, "git", "branch", "-a", "--format=%(refname:short)")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var branches []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		b := strings.TrimSpace(line)
		if b == "" || strings.Contains(b, "HEAD") {
			continue
		}
		b = strings.TrimPrefix(b, "remotes/")
		if !seen[b] {
			seen[b] = true
			branches = append(branches, b)
		}
	}
	return branches
}

// GithubGetFileContentTool fetches file contents or directory listings from a GitHub repository.
type GithubGetFileContentTool struct {
	client *Client
}

func NewGithubGetFileContentTool(client *Client) *GithubGetFileContentTool {
	return &GithubGetFileContentTool{client: client}
}

func (t *GithubGetFileContentTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "github_get_file_content",
		Category:           "github",
		Description:        "Fetches the decoded contents of a file or lists items in a directory from a GitHub repository.",
		ParameterSchema:    `{"type":"object","properties":{"repo_name":{"type":"string","description":"Repository name (e.g. 'my-app' or 'owner/my-app')"},"path":{"type":"string","description":"Path to file or directory inside the repository (use '' or '.' for root)"},"username":{"type":"string","description":"Repository owner/username (optional)"},"branch":{"type":"string","description":"Branch name, tag, or commit SHA (optional)"}},"required":["repo_name","path"]}`,
		PromptUsageTip:     "Pass path='README.md' for files or path='src/' for directory listings.",
		Risk:               tools.RiskLow,
		RequiredCapability: "github:read",
	}
}

func (t *GithubGetFileContentTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		RepoName string `json:"repo_name"`
		Path     string `json:"path"`
		Username string `json:"username"`
		Branch   string `json:"branch"`
	}
	if argsJSON != "" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}
	if strings.TrimSpace(args.RepoName) == "" {
		return toolError("repo_name is required"), nil
	}

	owner, repo := t.client.resolveOwnerAndRepo(ctx, args.Username, args.RepoName)
	if owner == "" {
		return toolError("no GitHub username/owner or GITHUB_TOKEN configured"), nil
	}

	cleanPath := strings.TrimLeft(args.Path, "/")
	if cleanPath == "." {
		cleanPath = ""
	}
	endpoint := fmt.Sprintf("/repos/%s/%s/contents/%s", url.PathEscape(owner), url.PathEscape(repo), cleanPath)
	if args.Branch != "" {
		endpoint += "?ref=" + url.QueryEscape(args.Branch)
	}

	status, body, err := t.client.doGet(ctx, endpoint)
	if err != nil {
		return toolError(fmt.Sprintf("error fetching GitHub repository contents: %v", err)), nil
	}
	if status != http.StatusOK {
		return toolError(fmt.Sprintf("failed to fetch content: status %d - %s", status, string(body))), nil
	}

	var dirItems []map[string]interface{}
	if err := json.Unmarshal(body, &dirItems); err == nil {
		items := make([]map[string]interface{}, 0, len(dirItems))
		for _, item := range dirItems {
			items = append(items, map[string]interface{}{
				"name":     item["name"],
				"path":     item["path"],
				"type":     item["type"],
				"size":     item["size"],
				"html_url": item["html_url"],
			})
		}
		return marshalToolSuccess(map[string]interface{}{
			"type":  "dir",
			"path":  cleanPath,
			"items": items,
		})
	}

	var fileObj map[string]interface{}
	if err := json.Unmarshal(body, &fileObj); err != nil {
		return toolError("unexpected GitHub contents API response format"), nil
	}

	itemType, _ := fileObj["type"].(string)
	if itemType != "file" {
		return marshalToolSuccess(map[string]interface{}{
			"type":     itemType,
			"name":     fileObj["name"],
			"path":     fileObj["path"],
			"html_url": fileObj["html_url"],
		})
	}

	encoding, _ := fileObj["encoding"].(string)
	rawContent, _ := fileObj["content"].(string)
	if encoding == "base64" {
		cleaned := strings.NewReplacer("\n", "", "\r", "").Replace(rawContent)
		decoded, decErr := base64.StdEncoding.DecodeString(cleaned)
		if decErr != nil {
			return toolError(fmt.Sprintf("failed to decode base64 content: %v", decErr)), nil
		}
		if utf8.Valid(decoded) {
			return marshalToolSuccess(map[string]interface{}{
				"type":     "file",
				"name":     fileObj["name"],
				"path":     fileObj["path"],
				"size":     fileObj["size"],
				"encoding": "utf-8",
				"content":  string(decoded),
				"html_url": fileObj["html_url"],
			})
		}
		return marshalToolSuccess(map[string]interface{}{
			"type":     "file",
			"name":     fileObj["name"],
			"path":     fileObj["path"],
			"size":     fileObj["size"],
			"encoding": "binary",
			"content":  "[Binary File content cannot be displayed]",
			"html_url": fileObj["html_url"],
		})
	}

	return marshalToolSuccess(map[string]interface{}{
		"type":     "file",
		"name":     fileObj["name"],
		"path":     fileObj["path"],
		"size":     fileObj["size"],
		"encoding": encoding,
		"content":  rawContent,
		"html_url": fileObj["html_url"],
	})
}

// GithubSearchCodeTool searches for code across GitHub repositories via the Search Code API.
type GithubSearchCodeTool struct {
	client *Client
}

func NewGithubSearchCodeTool(client *Client) *GithubSearchCodeTool {
	return &GithubSearchCodeTool{client: client}
}

func (t *GithubSearchCodeTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "github_search_code",
		Category:           "github",
		Description:        "Searches for code inside GitHub repositories using the GitHub Search Code API.",
		ParameterSchema:    `{"type":"object","properties":{"query":{"type":"string","description":"Search query string (e.g. 'get_user' or 'def main')"},"username":{"type":"string","description":"Target GitHub owner/username (optional)"},"repo_name":{"type":"string","description":"Restrict search to a specific repository name (optional)"},"page":{"type":"integer","description":"Result page number (default: 1)","default":1},"count":{"type":"integer","description":"Results per page (default: 10)","default":10}},"required":["query"]}`,
		PromptUsageTip:     "Use repo_name to narrow results to a specific repository.",
		Risk:               tools.RiskLow,
		RequiredCapability: "github:read",
	}
}

func (t *GithubSearchCodeTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args struct {
		Query    string `json:"query"`
		Username string `json:"username"`
		RepoName string `json:"repo_name"`
		Page     int    `json:"page"`
		Count    int    `json:"count"`
	}
	if argsJSON != "" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}
	if strings.TrimSpace(args.Query) == "" {
		return toolError("query is required"), nil
	}
	if args.Page <= 0 {
		args.Page = 1
	}
	if args.Count <= 0 {
		args.Count = 10
	}

	owner, repo := t.client.resolveOwnerAndRepo(ctx, args.Username, args.RepoName)
	qParts := []string{args.Query}
	if repo != "" {
		if owner != "" {
			qParts = append(qParts, fmt.Sprintf("repo:%s/%s", owner, repo))
		} else {
			qParts = append(qParts, fmt.Sprintf("repo:%s", repo))
		}
	} else if owner != "" {
		if !strings.Contains(args.Query, "repo:") && !strings.Contains(args.Query, "user:") && !strings.Contains(args.Query, "org:") {
			qParts = append(qParts, fmt.Sprintf("user:%s", owner))
		}
	}

	endpoint := fmt.Sprintf("/search/code?q=%s&page=%d&per_page=%d", url.QueryEscape(strings.Join(qParts, " ")), args.Page, args.Count)
	status, body, err := t.client.doGet(ctx, endpoint)
	if err != nil {
		return toolError(fmt.Sprintf("error searching code: %v", err)), nil
	}
	if status != http.StatusOK {
		return toolError(fmt.Sprintf("failed to search code: status %d - %s", status, string(body))), nil
	}

	var raw struct {
		TotalCount int `json:"total_count"`
		Items      []struct {
			Name       string `json:"name"`
			Path       string `json:"path"`
			HTMLURL    string `json:"html_url"`
			Repository struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return toolError(fmt.Sprintf("invalid search response: %v", err)), nil
	}

	items := make([]map[string]interface{}, 0, len(raw.Items))
	for _, item := range raw.Items {
		items = append(items, map[string]interface{}{
			"name":       item.Name,
			"path":       item.Path,
			"repository": item.Repository.FullName,
			"html_url":   item.HTMLURL,
		})
	}
	return marshalToolSuccess(map[string]interface{}{
		"total_count": raw.TotalCount,
		"items":       items,
	})
}
