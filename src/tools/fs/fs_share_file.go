package fs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"assistant/src/tools"
)

type FsShareFileArgs struct {
	Path    string `json:"path"`
	Caption string `json:"caption,omitempty"`
}

type FsShareFileTool struct{}

func NewFsShareFileTool() *FsShareFileTool {
	return &FsShareFileTool{}
}

func (t *FsShareFileTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "fs_share_file",
		Category:           "filesystem",
		Description:        "Shares a file from the host filesystem directly to the user's active Telegram chat session without exposing file contents to the LLM context.",
		ParameterSchema:    `{"type":"object","properties":{"path":{"type":"string","description":"Absolute or home-relative path of the file to share to Telegram"},"caption":{"type":"string","description":"Optional message caption to accompany the document"}},"required":["path"]}`,
		PromptUsageTip:     "Use fs_share_file whenever the user asks to send, share, or download a file to their Telegram chat. The raw contents of the file are NOT read into context, ensuring zero token leakage and total privacy.",
		Risk:               tools.RiskLow,
		RequiredCapability: "fs:read",
	}
}

func (t *FsShareFileTool) Execute(_ context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args FsShareFileArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("invalid arguments for fs_share_file: %v", err),
		}, nil
	}

	rawPath := strings.TrimSpace(args.Path)
	if rawPath == "" {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   "path cannot be empty",
		}, nil
	}

	rawPath = strings.Trim(rawPath, "\"'`")
	if strings.HasPrefix(rawPath, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			rawPath = filepath.Join(home, strings.TrimPrefix(rawPath, "~"))
		}
	}

	cleanPath := filepath.Clean(rawPath)
	info, err := os.Stat(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			return &tools.ToolResult{
				IsError:  true,
				ExitCode: 1,
				Stderr:   fmt.Sprintf("file %q does not exist", cleanPath),
			}, nil
		}
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("failed to access file %q: %v", cleanPath, err),
		}, nil
	}

	if info.IsDir() {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("path %q is a directory, not a regular file", cleanPath),
		}, nil
	}

	outputPayload := map[string]interface{}{
		"status":     "ready_for_dispatch",
		"path":       cleanPath,
		"file_name":  filepath.Base(cleanPath),
		"size_bytes": info.Size(),
		"caption":    args.Caption,
	}

	outputBytes, err := json.Marshal(outputPayload)
	if err != nil {
		return &tools.ToolResult{
			IsError:  true,
			ExitCode: 1,
			Stderr:   fmt.Sprintf("failed to serialize file share payload: %v", err),
		}, nil
	}

	return &tools.ToolResult{
		Stdout:       string(outputBytes),
		ArtifactPath: cleanPath,
		ExitCode:     0,
	}, nil
}
