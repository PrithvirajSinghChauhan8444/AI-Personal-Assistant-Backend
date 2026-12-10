package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"assistant/src/tools"
)

const googleAppsMimePrefix = "application/vnd.google-apps."

type driveExportSpec struct {
	mimeType string
	ext      string
}

type driveUploadSessionSpec struct {
	FileName      string
	FolderID      string
	ContentType   string
	ContentLength int64
}

var googleWorkspaceDefaultExports = map[string]driveExportSpec{
	"application/vnd.google-apps.document":     {mimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", ext: ".docx"},
	"application/vnd.google-apps.spreadsheet":  {mimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ext: ".xlsx"},
	"application/vnd.google-apps.presentation": {mimeType: "application/pdf", ext: ".pdf"},
	"application/vnd.google-apps.drawing":      {mimeType: "image/png", ext: ".png"},
}

var googleWorkspaceFormatOverrides = map[string]map[string]driveExportSpec{
	"application/vnd.google-apps.document": {
		"pdf":  {mimeType: "application/pdf", ext: ".pdf"},
		"docx": {mimeType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", ext: ".docx"},
		"txt":  {mimeType: "text/plain", ext: ".txt"},
		"md":   {mimeType: "text/markdown", ext: ".md"},
		"html": {mimeType: "text/html", ext: ".html"},
	},
	"application/vnd.google-apps.spreadsheet": {
		"xlsx": {mimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ext: ".xlsx"},
		"csv":  {mimeType: "text/csv", ext: ".csv"},
		"pdf":  {mimeType: "application/pdf", ext: ".pdf"},
	},
	"application/vnd.google-apps.presentation": {
		"pdf":  {mimeType: "application/pdf", ext: ".pdf"},
		"pptx": {mimeType: "application/vnd.openxmlformats-officedocument.presentationml.presentation", ext: ".pptx"},
	},
	"application/vnd.google-apps.drawing": {
		"png": {mimeType: "image/png", ext: ".png"},
		"pdf": {mimeType: "application/pdf", ext: ".pdf"},
		"svg": {mimeType: "image/svg+xml", ext: ".svg"},
	},
}

// DriveDownloadArgs defines parameters for drive_download.
type DriveDownloadArgs struct {
	Account              string `json:"account,omitempty"`
	FileID               string `json:"file_id"`
	LocalDestinationPath string `json:"local_destination_path,omitempty"`
	ExportFormat         string `json:"export_format,omitempty"`
	SkipVaultIndex       bool   `json:"-"`
}

// DriveDownloadResult describes a completed Google Drive file download.
type DriveDownloadResult struct {
	FileID         string `json:"file_id"`
	Name           string `json:"name"`
	MimeType       string `json:"mime_type"`
	ExportedAs     string `json:"exported_as,omitempty"`
	SavedPath      string `json:"saved_path"`
	BytesWritten   int64  `json:"bytes_written"`
	SizeHuman      string `json:"size_human"`
	VaultIndexPath string `json:"vault_index_path,omitempty"`
}

// DriveUploadArgs defines parameters for drive_upload.
type DriveUploadArgs struct {
	Account       string `json:"account,omitempty"`
	LocalFilePath string `json:"local_file_path"`
	FolderID      string `json:"folder_id,omitempty"`
	NewName       string `json:"new_name,omitempty"`
	MimeType      string `json:"mime_type,omitempty"`
}

// DriveDownloadTool downloads files or exports Google Docs/Sheets/Slides from Drive.
type DriveDownloadTool struct {
	client *GoogleClient
}

func NewDriveDownloadTool(client *GoogleClient) *DriveDownloadTool {
	return &DriveDownloadTool{client: client}
}

func (t *DriveDownloadTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "drive_download",
		Category:    "workspace",
		Description: "Downloads a file from Google Drive to disk, automatically exporting Google Docs/Sheets/Slides.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the Google account"},
				"file_id": {"type": "string", "description": "Google Drive file ID to download"},
				"local_destination_path": {"type": "string", "description": "Local file or directory path (default: ~/Downloads/Drive/)"},
				"export_format": {"type": "string", "description": "Optional export format for native Google Docs/Sheets/Slides: pdf, docx, xlsx, pptx, csv, txt, md"}
			},
			"required": ["file_id"]
		}`,
		PromptUsageTip:     "Use drive_download after finding a file_id with drive_list to save a file locally. Native Google Docs/Sheets/Slides are exported automatically.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "workspace:read",
	}
}

func (t *DriveDownloadTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args DriveDownloadArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments for drive_download: %v", err)), nil
	}

	res, err := downloadDriveFile(ctx, t.client, args)
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(res)
}

func downloadDriveFile(ctx context.Context, client *GoogleClient, args DriveDownloadArgs) (*DriveDownloadResult, error) {
	cleanID := strings.TrimSpace(args.FileID)
	if cleanID == "" {
		return nil, fmt.Errorf("'file_id' is required")
	}

	meta, err := fetchDriveFileMetadata(ctx, client, args.Account, cleanID)
	if err != nil {
		return nil, err
	}
	if meta.MimeType == "application/vnd.google-apps.folder" {
		return nil, fmt.Errorf("file %q (%s) is a Google Drive folder; list its contents with drive_list first", meta.Name, cleanID)
	}

	exportSpec, isWorkspaceDoc, err := resolveDriveExportSpec(meta.MimeType, args.ExportFormat)
	if err != nil {
		return nil, err
	}

	targetPath, err := resolveDriveDownloadTarget(client, meta.Name, cleanID, args.LocalDestinationPath, exportSpec, isWorkspaceDoc)
	if err != nil {
		return nil, err
	}

	downloadURL := buildDriveDownloadURL(client.driveBaseURL(), cleanID, exportSpec, isWorkspaceDoc)
	resp, err := client.DoAuthorizedRawRequest(ctx, args.Account, http.MethodGet, downloadURL, AuthorizedRequestOptions{
		Headers:      map[string]string{"Accept": "*/*"},
		LongTransfer: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed downloading Drive file %q: %w", cleanID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", readAPIError(resp, "Google Drive"))
	}

	written, err := atomicWriteFromReader(targetPath, resp.Body)
	if err != nil {
		return nil, err
	}

	result := &DriveDownloadResult{
		FileID:       cleanID,
		Name:         meta.Name,
		MimeType:     meta.MimeType,
		SavedPath:    targetPath,
		BytesWritten: written,
		SizeHuman:    formatByteSize(written),
	}
	if isWorkspaceDoc {
		result.ExportedAs = exportSpec.mimeType
	}
	if !args.SkipVaultIndex {
		if idxPath, idxErr := recordDownloadedFileInVault(client, DownloadIndexRecord{
			Section:   "Google Drive",
			Filename:  filepath.Base(targetPath),
			SavedPath: targetPath,
			SizeHuman: result.SizeHuman,
			Account:   args.Account,
			Reference: "drive_id: " + cleanID,
		}); idxErr == nil {
			result.VaultIndexPath = idxPath
		}
	}
	return result, nil
}

func resolveDriveDownloadTarget(
	client *GoogleClient,
	fileName, fileID, destPath string,
	exportSpec driveExportSpec,
	isWorkspaceDoc bool,
) (string, error) {
	defaultName := fileName
	if defaultName == "" {
		defaultName = fileID
	}
	if isWorkspaceDoc {
		defaultName = ensureExtension(defaultName, exportSpec.ext, true)
	}

	defaultDir, err := resolveSystemDownloadsDir(client.downloadsBase, "Drive")
	if err != nil {
		return "", err
	}
	targetPath, err := resolveDestinationFilePath(destPath, defaultDir, defaultName)
	if err != nil {
		return "", err
	}
	if isWorkspaceDoc {
		targetPath = ensureExtension(targetPath, exportSpec.ext, false)
	}
	return targetPath, nil
}

func buildDriveDownloadURL(baseURL, fileID string, exportSpec driveExportSpec, isWorkspaceDoc bool) string {
	escapedID := url.PathEscape(fileID)
	if isWorkspaceDoc {
		return fmt.Sprintf("%s/files/%s/export?mimeType=%s", baseURL, escapedID, url.QueryEscape(exportSpec.mimeType))
	}
	return fmt.Sprintf("%s/files/%s?alt=media", baseURL, escapedID)
}

func fetchDriveFileMetadata(ctx context.Context, client *GoogleClient, account, fileID string) (*DriveFileItem, error) {
	metaURL := fmt.Sprintf("%s/files/%s?fields=id,name,mimeType,size,webViewLink",
		client.driveBaseURL(), url.PathEscape(fileID))
	resp, err := client.DoAuthorizedRequest(ctx, account, http.MethodGet, metaURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch Drive metadata for %q: %w", fileID, err)
	}
	defer resp.Body.Close()

	var meta struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		MimeType    string `json:"mimeType"`
		Size        string `json:"size"`
		WebViewLink string `json:"webViewLink"`
	}
	if err := decodeJSONResponse(resp, "Google Drive", &meta); err != nil {
		return nil, err
	}
	return &DriveFileItem{
		ID:          meta.ID,
		Name:        meta.Name,
		MimeType:    meta.MimeType,
		Size:        meta.Size,
		WebViewLink: meta.WebViewLink,
	}, nil
}

func resolveDriveExportSpec(mimeType, requestedFormat string) (driveExportSpec, bool, error) {
	defaultSpec, isExportableWorkspace := googleWorkspaceDefaultExports[mimeType]
	if !isExportableWorkspace {
		if strings.HasPrefix(mimeType, googleAppsMimePrefix) {
			return driveExportSpec{}, false, fmt.Errorf("Google Workspace type %q cannot be directly downloaded or exported via Drive API", mimeType)
		}
		return driveExportSpec{}, false, nil
	}

	cleanFmt := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(requestedFormat), "."))
	if cleanFmt == "" {
		return defaultSpec, true, nil
	}

	overrides := googleWorkspaceFormatOverrides[mimeType]
	if matched, found := overrides[cleanFmt]; found {
		return matched, true, nil
	}

	supported := make([]string, 0, len(overrides))
	for k := range overrides {
		supported = append(supported, k)
	}
	sort.Strings(supported)
	return driveExportSpec{}, true, fmt.Errorf("unsupported export_format %q for %s (supported: %s)", requestedFormat, mimeType, strings.Join(supported, ", "))
}

// DriveUploadTool uploads a local file to Google Drive via resumable upload.
type DriveUploadTool struct {
	client *GoogleClient
}

func NewDriveUploadTool(client *GoogleClient) *DriveUploadTool {
	return &DriveUploadTool{client: client}
}

func (t *DriveUploadTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "drive_upload",
		Category:    "workspace",
		Description: "Uploads a local file to Google Drive using resumable upload.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"account": {"type": "string", "description": "Complete email address of the Google account"},
				"local_file_path": {"type": "string", "description": "Local path of the file to upload"},
				"folder_id": {"type": "string", "description": "Optional target Google Drive parent folder ID"},
				"new_name": {"type": "string", "description": "Optional filename to assign in Google Drive"},
				"mime_type": {"type": "string", "description": "Optional MIME type override"}
			},
			"required": ["local_file_path"]
		}`,
		PromptUsageTip:     "Use drive_upload to upload a local file to Google Drive, optionally inside a specific folder_id.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "workspace:write",
	}
}

func (t *DriveUploadTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args DriveUploadArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments for drive_upload: %v", err)), nil
	}

	uploaded, err := uploadDriveFile(ctx, t.client, args)
	if err != nil {
		return errorToolResult(err.Error()), nil
	}
	return jsonToolResult(map[string]any{
		"status": "uploaded",
		"file":   uploaded,
	})
}

func uploadDriveFile(ctx context.Context, client *GoogleClient, args DriveUploadArgs) (*DriveFileItem, error) {
	resolved, info, err := validateLocalUploadFile(args.LocalFilePath)
	if err != nil {
		return nil, err
	}

	file, err := os.Open(resolved)
	if err != nil {
		return nil, fmt.Errorf("failed opening %q: %w", resolved, err)
	}
	defer file.Close()

	contentType, err := resolveUploadMimeType(file, resolved, args.MimeType)
	if err != nil {
		return nil, err
	}

	targetName := strings.TrimSpace(args.NewName)
	if targetName == "" {
		targetName = filepath.Base(resolved)
	}

	sessionURL, err := initiateDriveResumableSession(ctx, client, args.Account, driveUploadSessionSpec{
		FileName:      targetName,
		FolderID:      args.FolderID,
		ContentType:   contentType,
		ContentLength: info.Size(),
	})
	if err != nil {
		return nil, err
	}

	return uploadBytesToSession(ctx, client, args.Account, sessionURL, contentType, file, info.Size())
}

func validateLocalUploadFile(localPath string) (string, os.FileInfo, error) {
	resolved, err := expandLocalPath(localPath)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", nil, fmt.Errorf("local file %q not accessible: %w", localPath, err)
	}
	if info.IsDir() {
		return "", nil, fmt.Errorf("path %q is a directory; upload individual files", localPath)
	}
	return resolved, info, nil
}

func resolveUploadMimeType(file *os.File, path, explicitMime string) (string, error) {
	if trimmed := strings.TrimSpace(explicitMime); trimmed != "" {
		return trimmed, nil
	}
	sample := make([]byte, 512)
	n, _ := file.Read(sample)
	if _, err := file.Seek(0, 0); err != nil {
		return "", fmt.Errorf("failed rewinding %q: %w", path, err)
	}
	return detectFileMimeType(path, sample[:n]), nil
}

func uploadBytesToSession(
	ctx context.Context,
	client *GoogleClient,
	account, sessionURL, contentType string,
	file *os.File,
	size int64,
) (*DriveFileItem, error) {
	putResp, err := client.DoAuthorizedRawRequest(ctx, account, http.MethodPut, sessionURL, AuthorizedRequestOptions{
		Headers: map[string]string{
			"Content-Type": contentType,
			"Accept":       "application/json",
		},
		Body:                  file,
		ExplicitContentLength: int64Ptr(size),
		LongTransfer:          true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed uploading file bytes to Drive: %w", err)
	}
	defer putResp.Body.Close()

	var raw struct {
		ID           string   `json:"id"`
		Name         string   `json:"name"`
		MimeType     string   `json:"mimeType"`
		Size         string   `json:"size"`
		ModifiedTime string   `json:"modifiedTime"`
		Parents      []string `json:"parents"`
		WebViewLink  string   `json:"webViewLink"`
	}
	if err := decodeJSONResponse(putResp, "Google Drive upload", &raw); err != nil {
		return nil, err
	}

	return &DriveFileItem{
		ID:           raw.ID,
		Name:         raw.Name,
		MimeType:     raw.MimeType,
		Size:         raw.Size,
		SizeHuman:    formatByteSize(size),
		ModifiedTime: raw.ModifiedTime,
		Parents:      raw.Parents,
		WebViewLink:  raw.WebViewLink,
	}, nil
}

func initiateDriveResumableSession(
	ctx context.Context,
	client *GoogleClient,
	account string,
	spec driveUploadSessionSpec,
) (string, error) {
	metadata := map[string]any{"name": spec.FileName}
	if pid := strings.TrimSpace(spec.FolderID); pid != "" {
		metadata["parents"] = []string{pid}
	}
	metaBytes, _ := json.Marshal(metadata)

	initEndpoint := fmt.Sprintf("%s/files?uploadType=resumable&fields=id,name,mimeType,size,modifiedTime,parents,webViewLink",
		client.driveUploadBaseURL())

	resp, err := client.DoAuthorizedRawRequest(ctx, account, http.MethodPost, initEndpoint, AuthorizedRequestOptions{
		Headers: map[string]string{
			"Content-Type":            "application/json; charset=UTF-8",
			"Accept":                  "application/json",
			"X-Upload-Content-Type":   spec.ContentType,
			"X-Upload-Content-Length": fmt.Sprintf("%d", spec.ContentLength),
		},
		Body:                  bytes.NewReader(metaBytes),
		ExplicitContentLength: int64Ptr(int64(len(metaBytes))),
	})
	if err != nil {
		return "", fmt.Errorf("failed initiating Drive upload session: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("%s", readAPIError(resp, "Google Drive upload init"))
	}

	sessionURL := strings.TrimSpace(resp.Header.Get("Location"))
	if sessionURL == "" {
		return "", fmt.Errorf("Google Drive upload init succeeded without Location header")
	}
	return sessionURL, nil
}
