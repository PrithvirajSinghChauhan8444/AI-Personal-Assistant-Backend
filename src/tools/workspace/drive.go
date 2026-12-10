package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"assistant/src/tools"
)

const (
	defaultDrivePageLimit = 20
	maxDrivePageLimit     = 100
)

// DriveFileItem represents metadata for a Google Drive file or folder.
type DriveFileItem struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	MimeType     string   `json:"mime_type"`
	Size         string   `json:"size,omitempty"`
	SizeHuman    string   `json:"size_human,omitempty"`
	ModifiedTime string   `json:"modified_time,omitempty"`
	Parents      []string `json:"parents,omitempty"`
	WebViewLink  string   `json:"web_view_link,omitempty"`
}

// DriveListArgs defines parameters for drive_list.
type DriveListArgs struct {
	Account  string `json:"account,omitempty"`
	Query    string `json:"query,omitempty"`
	FolderID string `json:"folder_id,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

// DriveCreateFolderArgs defines parameters for drive_create_folder.
type DriveCreateFolderArgs struct {
	Account        string `json:"account,omitempty"`
	FolderName     string `json:"folder_name"`
	ParentFolderID string `json:"parent_folder_id,omitempty"`
}

// DriveDeleteArgs defines parameters for drive_delete.
type DriveDeleteArgs struct {
	Account   string `json:"account,omitempty"`
	FileID    string `json:"file_id"`
	Permanent bool   `json:"permanent,omitempty"`
}

// DriveGetAboutArgs defines parameters for drive_get_about.
type DriveGetAboutArgs struct {
	Account string `json:"account,omitempty"`
}

// DriveListTool lists or searches files and folders on Google Drive.
type DriveListTool struct {
	client *GoogleClient
}

func NewDriveListTool(client *GoogleClient) *DriveListTool {
	return &DriveListTool{client: client}
}

func (t *DriveListTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "drive_list",
		Category:    "workspace",
		Description: "Lists or searches files and folders on Google Drive.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the Google account"},
				"query": {"type": "string", "description": "Optional Drive search query (e.g. \"name contains 'report'\" or \"mimeType = 'application/vnd.google-apps.folder'\")"},
				"folder_id": {"type": "string", "description": "Optional parent folder ID to list files inside"},
				"limit": {"type": "integer", "description": "Maximum files to return (default: 20, max: 100)"}
			}
		}`,
		PromptUsageTip:     "Use drive_list to browse Google Drive folders, find file IDs for download/deletion, or locate destination folder IDs for upload.",
		Risk:               tools.RiskLow,
		RequiredCapability: "workspace:read",
	}
}

func (t *DriveListTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args DriveListArgs
	if argsJSON != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return errorToolResult(fmt.Sprintf("invalid arguments for drive_list: %v", err)), nil
		}
	}

	items, err := fetchDriveFileList(ctx, t.client, args)
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"count": len(items),
		"files": items,
	})
}

func fetchDriveFileList(ctx context.Context, client *GoogleClient, args DriveListArgs) ([]DriveFileItem, error) {
	params := url.Values{}
	params.Set("pageSize", strconv.Itoa(clampPageLimit(args.Limit, defaultDrivePageLimit, maxDrivePageLimit)))
	params.Set("fields", "nextPageToken,files(id,name,mimeType,size,modifiedTime,parents,webViewLink)")
	params.Set("orderBy", "folder,modifiedTime desc")
	if q := buildDriveListQuery(args.Query, args.FolderID); q != "" {
		params.Set("q", q)
	}

	endpoint := fmt.Sprintf("%s/files?%s", client.driveBaseURL(), params.Encode())
	resp, err := client.DoAuthorizedRequest(ctx, args.Account, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to query Google Drive: %w", err)
	}
	defer resp.Body.Close()

	var raw struct {
		Files []struct {
			ID           string   `json:"id"`
			Name         string   `json:"name"`
			MimeType     string   `json:"mimeType"`
			Size         string   `json:"size"`
			ModifiedTime string   `json:"modifiedTime"`
			Parents      []string `json:"parents"`
			WebViewLink  string   `json:"webViewLink"`
		} `json:"files"`
	}
	if err := decodeJSONResponse(resp, "Google Drive", &raw); err != nil {
		return nil, err
	}

	items := make([]DriveFileItem, 0, len(raw.Files))
	for _, f := range raw.Files {
		item := DriveFileItem{
			ID:           f.ID,
			Name:         f.Name,
			MimeType:     f.MimeType,
			Size:         f.Size,
			ModifiedTime: f.ModifiedTime,
			Parents:      f.Parents,
			WebViewLink:  f.WebViewLink,
		}
		if sz, err := strconv.ParseInt(f.Size, 10, 64); err == nil && sz > 0 {
			item.SizeHuman = formatByteSize(sz)
		}
		items = append(items, item)
	}
	return items, nil
}

func buildDriveListQuery(query, folderID string) string {
	var clauses []string
	trimmedQ := strings.TrimSpace(query)
	if trimmedQ != "" {
		clauses = append(clauses, "("+trimmedQ+")")
	}
	trimmedFolder := strings.TrimSpace(folderID)
	if trimmedFolder != "" {
		escaped := strings.ReplaceAll(trimmedFolder, "'", "\\'")
		clauses = append(clauses, fmt.Sprintf("'%s' in parents", escaped))
	}
	if !strings.Contains(strings.ToLower(trimmedQ), "trashed") {
		clauses = append(clauses, "trashed = false")
	}
	return strings.Join(clauses, " and ")
}

// DriveCreateFolderTool creates a folder on Google Drive.
type DriveCreateFolderTool struct {
	client *GoogleClient
}

func NewDriveCreateFolderTool(client *GoogleClient) *DriveCreateFolderTool {
	return &DriveCreateFolderTool{client: client}
}

func (t *DriveCreateFolderTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "drive_create_folder",
		Category:    "workspace",
		Description: "Creates a new folder on Google Drive, optionally inside a parent folder.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the Google account"},
				"folder_name": {"type": "string", "description": "Name of the folder to create"},
				"parent_folder_id": {"type": "string", "description": "Optional parent folder ID"}
			},
			"required": ["folder_name"]
		}`,
		PromptUsageTip:     "Use drive_create_folder before drive_upload when organizing uploaded files into a new Drive folder.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "workspace:write",
	}
}

func (t *DriveCreateFolderTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args DriveCreateFolderArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments for drive_create_folder: %v", err)), nil
	}
	folderName := strings.TrimSpace(args.FolderName)
	if folderName == "" {
		return errorToolResult("'folder_name' is required"), nil
	}

	payload := map[string]any{
		"name":     folderName,
		"mimeType": "application/vnd.google-apps.folder",
	}
	if pid := strings.TrimSpace(args.ParentFolderID); pid != "" {
		payload["parents"] = []string{pid}
	}

	bodyBytes, _ := json.Marshal(payload)
	endpoint := fmt.Sprintf("%s/files?fields=id,name,mimeType,parents,webViewLink", t.client.driveBaseURL())
	resp, err := t.client.DoAuthorizedRequest(ctx, args.Account, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed to create Drive folder: %v", err)), nil
	}
	defer resp.Body.Close()

	var created DriveFileItem
	if err := decodeJSONResponse(resp, "Google Drive", &created); err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"status": "created",
		"folder": created,
	})
}

// DriveDeleteTool trashes or permanently deletes a file or folder on Google Drive.
type DriveDeleteTool struct {
	client *GoogleClient
}

func NewDriveDeleteTool(client *GoogleClient) *DriveDeleteTool {
	return &DriveDeleteTool{client: client}
}

func (t *DriveDeleteTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "drive_delete",
		Category:    "workspace",
		Description: "Moves a Google Drive file or folder to Trash (default) or permanently deletes it.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the Google account"},
				"file_id": {"type": "string", "description": "Google Drive file or folder ID"},
				"permanent": {"type": "boolean", "description": "If true, permanently deletes instead of moving to Trash (default: false)"}
			},
			"required": ["file_id"]
		}`,
		PromptUsageTip:     "Use drive_delete only when explicitly asked to remove a Google Drive file. Prefer permanent=false (Trash) unless permanent deletion is required.",
		Risk:               tools.RiskHigh,
		RequiredCapability: "workspace:write",
	}
}

func (t *DriveDeleteTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args DriveDeleteArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments for drive_delete: %v", err)), nil
	}
	fileID := strings.TrimSpace(args.FileID)
	if fileID == "" {
		return errorToolResult("'file_id' is required"), nil
	}

	endpoint := fmt.Sprintf("%s/files/%s", t.client.driveBaseURL(), url.PathEscape(fileID))
	var resp *http.Response
	var err error
	if args.Permanent {
		resp, err = t.client.DoAuthorizedRequest(ctx, args.Account, http.MethodDelete, endpoint, nil)
	} else {
		patchBody, _ := json.Marshal(map[string]bool{"trashed": true})
		resp, err = t.client.DoAuthorizedRequest(ctx, args.Account, http.MethodPatch, endpoint, bytes.NewReader(patchBody))
	}
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed to delete Drive file: %v", err)), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return errorToolResult(readAPIError(resp, "Google Drive")), nil
	}

	action := "trashed"
	if args.Permanent {
		action = "permanently_deleted"
	}
	return jsonToolResult(map[string]any{
		"status":  action,
		"file_id": fileID,
	})
}

// DriveGetAboutTool retrieves Google Drive account identity and storage quota.
type DriveGetAboutTool struct {
	client *GoogleClient
}

func NewDriveGetAboutTool(client *GoogleClient) *DriveGetAboutTool {
	return &DriveGetAboutTool{client: client}
}

func (t *DriveGetAboutTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "drive_get_about",
		Category:    "workspace",
		Description: "Retrieves Google Drive user info and storage quota usage/free space.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the Google account"}
			}
		}`,
		PromptUsageTip:     "Use drive_get_about to check available Google Drive storage space and authenticated user details.",
		Risk:               tools.RiskLow,
		RequiredCapability: "workspace:read",
	}
}

func (t *DriveGetAboutTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args DriveGetAboutArgs
	if argsJSON != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return errorToolResult(fmt.Sprintf("invalid arguments for drive_get_about: %v", err)), nil
		}
	}

	endpoint := fmt.Sprintf("%s/about?fields=storageQuota,user", t.client.driveBaseURL())
	resp, err := t.client.DoAuthorizedRequest(ctx, args.Account, http.MethodGet, endpoint, nil)
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed to query Drive about info: %v", err)), nil
	}
	defer resp.Body.Close()

	var about struct {
		User struct {
			DisplayName  string `json:"displayName"`
			EmailAddress string `json:"emailAddress"`
		} `json:"user"`
		StorageQuota struct {
			Limit             string `json:"limit"`
			Usage             string `json:"usage"`
			UsageInDrive      string `json:"usageInDrive"`
			UsageInDriveTrash string `json:"usageInDriveTrash"`
		} `json:"storageQuota"`
	}
	if err := decodeJSONResponse(resp, "Google Drive", &about); err != nil {
		return errorToolResult(err.Error()), nil
	}

	limit, _ := strconv.ParseInt(about.StorageQuota.Limit, 10, 64)
	usage, _ := strconv.ParseInt(about.StorageQuota.Usage, 10, 64)
	inDrive, _ := strconv.ParseInt(about.StorageQuota.UsageInDrive, 10, 64)
	inTrash, _ := strconv.ParseInt(about.StorageQuota.UsageInDriveTrash, 10, 64)
	free := max(int64(0), limit-usage)

	return jsonToolResult(map[string]any{
		"user": map[string]string{
			"display_name":  about.User.DisplayName,
			"email_address": about.User.EmailAddress,
		},
		"storage": map[string]any{
			"limit":                formatByteSize(limit),
			"usage_total":          formatByteSize(usage),
			"usage_in_drive":       formatByteSize(inDrive),
			"usage_in_drive_trash": formatByteSize(inTrash),
			"free_space":           formatByteSize(free),
			"limit_bytes":          limit,
			"usage_bytes":          usage,
			"free_space_bytes":     free,
		},
	})
}
