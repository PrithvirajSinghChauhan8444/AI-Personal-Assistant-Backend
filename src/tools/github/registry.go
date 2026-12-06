package github

import "assistant/src/tools"

// GetAllTools returns all Layer 3 native GitHub tools bound to a shared Client.
func GetAllTools(configDir string) []tools.Tool {
	client := NewClient(configDir)
	return []tools.Tool{
		NewGithubAuthStatusTool(client),
		NewGithubGetProfileTool(client),
		NewGithubListReposTool(client),
		NewGithubGetRecentActivityTool(client),
		NewGithubListCommitsTool(client),
		NewGithubListBranchesTool(client),
		NewGithubGetFileContentTool(client),
		NewGithubSearchCodeTool(client),
	}
}
