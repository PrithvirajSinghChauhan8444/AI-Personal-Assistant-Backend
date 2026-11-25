package fs

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"assistant/src/tools"
)

const (
	defaultDirMaxFiles = 25
	hardDirMaxFiles    = 100
)

// FsShareFileArgs defines input arguments for fs_share_file.
type FsShareFileArgs struct {
	Path          string   `json:"path,omitempty"`
	Paths         []string `json:"paths,omitempty"`
	Caption       string   `json:"caption,omitempty"`
	DirectoryMode string   `json:"directory_mode,omitempty"`
	Recursive     *bool    `json:"recursive,omitempty"`
	IncludeHidden bool     `json:"include_hidden,omitempty"`
	MaxFiles      int      `json:"max_files,omitempty"`
}

// ShareOptions controls directory expansion and packaging behavior.
type ShareOptions struct {
	Caption       string
	DirectoryMode string // "archive" (default) or "files"
	Recursive     bool
	IncludeHidden bool
	MaxFiles      int
}

// PrepareShareResult holds resolved deliverable items and any pre-dispatch errors or skips.
type PrepareShareResult struct {
	Items  []ShareFileItem
	Issues []ShareFileDeliveryResult
}

type FsShareFileTool struct{}

func NewFsShareFileTool() *FsShareFileTool {
	return &FsShareFileTool{}
}

func (t *FsShareFileTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "fs_share_file",
		Category:           "filesystem",
		Description:        "Shares one or more files, glob matches, or directories directly to the user's active Telegram chat session and returns delivery confirmation without exposing file contents to the LLM context.",
		ParameterSchema:    `{"type":"object","properties":{"path":{"type":"string","description":"Absolute or home-relative path of a file, directory, or glob pattern to share to Telegram"},"paths":{"type":"array","items":{"type":"string"},"description":"List of specific file, directory, or glob paths to share in one batch"},"caption":{"type":"string","description":"Optional message caption to accompany the shared file(s)"},"directory_mode":{"type":"string","enum":["archive","files"],"description":"How to share directories: 'archive' (default, packages as a .zip preserving folder structure) or 'files' (sends regular files individually)"},"recursive":{"type":"boolean","description":"Include subdirectories when sharing a directory (default: true)"},"include_hidden":{"type":"boolean","description":"Include hidden dotfiles/dotdirs inside shared directories (default: false)"},"max_files":{"type":"integer","description":"Maximum individual files to send per directory when directory_mode='files' (default: 25, max: 100)"}}}`,
		PromptUsageTip:     "Use fs_share_file whenever the user asks to send, share, or download single files, multiple specific files (via 'paths'), or directories (automatically archived as .zip or sent as individual files) to Telegram. Inspect the returned status/results for delivery confirmation.",
		Risk:               tools.RiskLow,
		RequiredCapability: "fs:read",
	}
}

func (t *FsShareFileTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args FsShareFileArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return errorToolResult(fmt.Sprintf("invalid arguments for fs_share_file: %v", err)), nil
	}

	rawTargets := collectShareTargets(args.Path, args.Paths)
	if len(rawTargets) == 0 {
		return errorToolResult("path cannot be empty"), nil
	}

	dirMode, err := normalizeDirectoryMode(args.DirectoryMode)
	if err != nil {
		return errorToolResult(err.Error()), nil
	}

	recursive := true
	if args.Recursive != nil {
		recursive = *args.Recursive
	}

	prep := PrepareShareItems(rawTargets, ShareOptions{
		Caption:       args.Caption,
		DirectoryMode: dirMode,
		Recursive:     recursive,
		IncludeHidden: args.IncludeHidden,
		MaxFiles:      args.MaxFiles,
	})

	if len(prep.Items) == 0 {
		if len(prep.Issues) > 0 {
			return errorToolResult(summarizeIssues(prep.Issues)), nil
		}
		return errorToolResult("no shareable files found"), nil
	}

	// If this turn belongs to an active chat session with a registered share handler,
	// dispatch synchronously and return real platform delivery confirmation.
	if execCtx, ok := tools.ExecutionContextFrom(ctx); ok && execCtx.SessionID != "" {
		if handler, hasHandler := GetSessionShareHandler(execCtx.SessionID); hasHandler {
			defer CleanupShareItems(prep.Items)
			return executeSynchronousShare(ctx, handler, prep)
		}
	}

	return buildFallbackDispatchResult(prep, args.Caption)
}

func executeSynchronousShare(ctx context.Context, handler SessionShareHandler, prep PrepareShareResult) (*tools.ToolResult, error) {
	deliveryResults, err := handler.ShareFiles(ctx, prep.Items)
	allResults := make([]ShareFileDeliveryResult, 0, len(deliveryResults)+len(prep.Issues))
	allResults = append(allResults, deliveryResults...)
	allResults = append(allResults, prep.Issues...)

	var deliveredCount, failedCount, skippedCount int
	var firstArtifact string
	for _, r := range allResults {
		switch r.Status {
		case "sent":
			deliveredCount++
			if firstArtifact == "" {
				firstArtifact = r.Path
			}
		case "skipped":
			skippedCount++
		default:
			failedCount++
		}
	}

	overallStatus := "sent"
	if deliveredCount == 0 && (failedCount > 0 || err != nil) {
		overallStatus = "failed"
	} else if failedCount > 0 || skippedCount > 0 {
		overallStatus = "partial"
	}

	payload := map[string]interface{}{
		"status":          overallStatus,
		"dispatched":      true,
		"total_requested": len(allResults),
		"delivered_count": deliveredCount,
		"failed_count":    failedCount,
		"skipped_count":   skippedCount,
		"results":         allResults,
	}
	if err != nil {
		payload["error"] = err.Error()
	}

	outputBytes, marshalErr := json.Marshal(payload)
	if marshalErr != nil {
		return errorToolResult(fmt.Sprintf("failed to serialize file share confirmation: %v", marshalErr)), nil
	}

	if overallStatus == "failed" {
		errMsg := summarizeIssues(allResults)
		if err != nil && errMsg == "" {
			errMsg = err.Error()
		}
		return &tools.ToolResult{
			Stdout:   string(outputBytes),
			Stderr:   errMsg,
			IsError:  true,
			ExitCode: 1,
		}, nil
	}

	return &tools.ToolResult{
		Stdout:       string(outputBytes),
		ArtifactPath: firstArtifact,
		ExitCode:     0,
	}, nil
}

func buildFallbackDispatchResult(prep PrepareShareResult, caption string) (*tools.ToolResult, error) {
	var outputPayload map[string]interface{}
	if len(prep.Items) == 1 && len(prep.Issues) == 0 {
		item := prep.Items[0]
		outputPayload = map[string]interface{}{
			"status":      "ready_for_dispatch",
			"path":        item.FilePath,
			"file_name":   item.FileName,
			"size_bytes":  item.SizeBytes,
			"caption":     caption,
			"is_archive":  item.IsArchive,
			"source_path": item.SourcePath,
			"file_count":  item.FileCount,
			"items":       prep.Items,
		}
	} else {
		outputPayload = map[string]interface{}{
			"status":      "ready_for_dispatch",
			"total_files": len(prep.Items),
			"items":       prep.Items,
			"issues":      prep.Issues,
		}
	}

	outputBytes, err := json.Marshal(outputPayload)
	if err != nil {
		CleanupShareItems(prep.Items)
		return errorToolResult(fmt.Sprintf("failed to serialize file share payload: %v", err)), nil
	}

	return &tools.ToolResult{
		Stdout:       string(outputBytes),
		ArtifactPath: prep.Items[0].FilePath,
		ExitCode:     0,
	}, nil
}

// PrepareShareItems resolves files, globs, and directories into validated ShareFileItem entries.
func PrepareShareItems(rawTargets []string, opts ShareOptions) PrepareShareResult {
	var result PrepareShareResult

	dirMode, err := normalizeDirectoryMode(opts.DirectoryMode)
	if err != nil {
		result.Issues = append(result.Issues, ShareFileDeliveryResult{
			Status: "failed",
			Error:  err.Error(),
		})
		return result
	}

	maxFiles := opts.MaxFiles
	if maxFiles <= 0 {
		maxFiles = defaultDirMaxFiles
	} else if maxFiles > hardDirMaxFiles {
		maxFiles = hardDirMaxFiles
	}

	resolvedPaths, resolveIssues := expandAllTargets(rawTargets)
	result.Issues = append(result.Issues, resolveIssues...)

	seen := make(map[string]bool)
	for _, cleanPath := range resolvedPaths {
		if seen[cleanPath] {
			continue
		}
		seen[cleanPath] = true

		info, statErr := os.Stat(cleanPath)
		if statErr != nil {
			errMsg := fmt.Sprintf("failed to access file %q: %v", cleanPath, statErr)
			if os.IsNotExist(statErr) {
				errMsg = fmt.Sprintf("file %q does not exist", cleanPath)
			}
			result.Issues = append(result.Issues, ShareFileDeliveryResult{
				Path:     cleanPath,
				FileName: filepath.Base(cleanPath),
				Status:   "failed",
				Error:    errMsg,
			})
			continue
		}

		if info.IsDir() {
			if dirMode == "files" {
				dirItems, dirIssues := collectDirectoryFiles(cleanPath, opts.Recursive, opts.IncludeHidden, maxFiles)
				result.Items = append(result.Items, dirItems...)
				result.Issues = append(result.Issues, dirIssues...)
			} else {
				archiveItem, issue := packageDirectoryArchive(cleanPath, opts.Recursive, opts.IncludeHidden)
				if issue != nil {
					result.Issues = append(result.Issues, *issue)
				} else if archiveItem != nil {
					result.Items = append(result.Items, *archiveItem)
				}
			}
			continue
		}

		if info.Size() == 0 {
			result.Issues = append(result.Issues, ShareFileDeliveryResult{
				Path:      cleanPath,
				FileName:  filepath.Base(cleanPath),
				SizeBytes: 0,
				Status:    "skipped",
				Error:     fmt.Sprintf("file %q is empty (0 bytes); Telegram does not allow sending empty files", cleanPath),
			})
			continue
		}

		result.Items = append(result.Items, ShareFileItem{
			FilePath:  cleanPath,
			FileName:  filepath.Base(cleanPath),
			SizeBytes: info.Size(),
		})
	}

	assignCaptions(result.Items, opts.Caption)
	return result
}

func collectShareTargets(single string, multi []string) []string {
	var targets []string
	if trimmed := strings.TrimSpace(single); trimmed != "" {
		targets = append(targets, trimmed)
	}
	for _, p := range multi {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			targets = append(targets, trimmed)
		}
	}
	return targets
}

func normalizeDirectoryMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "", "archive", "zip":
		return "archive", nil
	case "files":
		return "files", nil
	default:
		return "", fmt.Errorf("invalid directory_mode %q: must be 'archive' or 'files'", mode)
	}
}

// NormalizeSharePath trims quotes and expands leading '~' into a clean path.
func NormalizeSharePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.Trim(trimmed, "\"'`")
	if trimmed == "" {
		return ""
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			suffix := strings.TrimPrefix(strings.TrimPrefix(trimmed, "~"), "/")
			if suffix == "" {
				trimmed = home
			} else {
				trimmed = filepath.Join(home, suffix)
			}
		}
	}
	return filepath.Clean(trimmed)
}

func expandAllTargets(rawTargets []string) ([]string, []ShareFileDeliveryResult) {
	var expanded []string
	var issues []ShareFileDeliveryResult

	for _, raw := range rawTargets {
		cleanPath := NormalizeSharePath(raw)
		if cleanPath == "" {
			continue
		}

		if _, err := os.Stat(cleanPath); err == nil {
			expanded = append(expanded, cleanPath)
			continue
		} else if os.IsNotExist(err) && hasGlobMeta(cleanPath) {
			matches, globErr := filepath.Glob(cleanPath)
			if globErr != nil {
				issues = append(issues, ShareFileDeliveryResult{
					Path:   cleanPath,
					Status: "failed",
					Error:  fmt.Sprintf("invalid glob pattern %q: %v", cleanPath, globErr),
				})
				continue
			}
			if len(matches) == 0 {
				issues = append(issues, ShareFileDeliveryResult{
					Path:   cleanPath,
					Status: "failed",
					Error:  fmt.Sprintf("no files matched pattern %q", cleanPath),
				})
				continue
			}
			sort.Strings(matches)
			for _, m := range matches {
				expanded = append(expanded, filepath.Clean(m))
			}
			continue
		}

		// Defer exact stat error reporting to caller loop
		expanded = append(expanded, cleanPath)
	}

	return expanded, issues
}

func hasGlobMeta(path string) bool {
	return strings.ContainsAny(path, "*?[")
}

func collectDirectoryFiles(dirPath string, recursive, includeHidden bool, maxFiles int) ([]ShareFileItem, []ShareFileDeliveryResult) {
	var filePaths []string
	var issues []ShareFileDeliveryResult
	cleanRoot := filepath.Clean(dirPath)

	walkErr := filepath.WalkDir(cleanRoot, func(currentPath string, d fs.DirEntry, err error) error {
		if err != nil {
			issues = append(issues, ShareFileDeliveryResult{
				Path:       currentPath,
				FileName:   filepath.Base(currentPath),
				SourcePath: cleanRoot,
				Status:     "failed",
				Error:      fmt.Sprintf("failed to access %q: %v", currentPath, err),
			})
			return nil
		}
		if currentPath == cleanRoot {
			return nil
		}

		name := d.Name()
		if !includeHidden && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		if d.IsDir() {
			if !recursive {
				return fs.SkipDir
			}
			return nil
		}

		if d.Type().IsRegular() {
			filePaths = append(filePaths, currentPath)
		}
		return nil
	})

	if walkErr != nil {
		issues = append(issues, ShareFileDeliveryResult{
			Path:   cleanRoot,
			Status: "failed",
			Error:  fmt.Sprintf("failed to walk directory %q: %v", cleanRoot, walkErr),
		})
		return nil, issues
	}

	sort.Strings(filePaths)
	if len(filePaths) == 0 {
		issues = append(issues, ShareFileDeliveryResult{
			Path:     cleanRoot,
			FileName: filepath.Base(cleanRoot),
			Status:   "failed",
			Error:    fmt.Sprintf("directory %q is empty (no shareable regular files found)", cleanRoot),
		})
		return nil, issues
	}

	if len(filePaths) > maxFiles {
		issues = append(issues, ShareFileDeliveryResult{
			Path:       cleanRoot,
			FileName:   filepath.Base(cleanRoot),
			SourcePath: cleanRoot,
			Status:     "skipped",
			Error:      fmt.Sprintf("directory %q has %d files; truncated to max_files=%d (use directory_mode='archive' to send the entire directory as a zip)", cleanRoot, len(filePaths), maxFiles),
		})
		filePaths = filePaths[:maxFiles]
	}

	var items []ShareFileItem
	for _, fp := range filePaths {
		info, err := os.Stat(fp)
		if err != nil {
			issues = append(issues, ShareFileDeliveryResult{
				Path:       fp,
				FileName:   filepath.Base(fp),
				SourcePath: cleanRoot,
				Status:     "failed",
				Error:      err.Error(),
			})
			continue
		}
		if info.Size() == 0 {
			issues = append(issues, ShareFileDeliveryResult{
				Path:       fp,
				FileName:   filepath.Base(fp),
				SourcePath: cleanRoot,
				Status:     "skipped",
				Error:      fmt.Sprintf("skipped empty (0-byte) file %q", fp),
			})
			continue
		}
		rel, _ := filepath.Rel(cleanRoot, fp)
		items = append(items, ShareFileItem{
			FilePath:   fp,
			FileName:   filepath.ToSlash(rel),
			SizeBytes:  info.Size(),
			SourcePath: cleanRoot,
		})
	}

	if len(items) == 0 && len(issues) == 0 {
		issues = append(issues, ShareFileDeliveryResult{
			Path:   cleanRoot,
			Status: "failed",
			Error:  fmt.Sprintf("directory %q contains no non-empty shareable files", cleanRoot),
		})
	}

	return items, issues
}

func packageDirectoryArchive(dirPath string, recursive, includeHidden bool) (*ShareFileItem, *ShareFileDeliveryResult) {
	cleanRoot := filepath.Clean(dirPath)
	rootBase := filepath.Base(cleanRoot)
	if rootBase == "" || rootBase == "." || rootBase == string(filepath.Separator) {
		rootBase = "archive"
	}

	var filesToZip []string
	walkErr := filepath.WalkDir(cleanRoot, func(currentPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if currentPath == cleanRoot {
			return nil
		}
		name := d.Name()
		if !includeHidden && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if !recursive {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			filesToZip = append(filesToZip, currentPath)
		}
		return nil
	})
	if walkErr != nil {
		return nil, &ShareFileDeliveryResult{
			Path:   cleanRoot,
			Status: "failed",
			Error:  fmt.Sprintf("failed to inspect directory %q: %v", cleanRoot, walkErr),
		}
	}

	sort.Strings(filesToZip)
	if len(filesToZip) == 0 {
		return nil, &ShareFileDeliveryResult{
			Path:     cleanRoot,
			FileName: rootBase,
			Status:   "failed",
			Error:    fmt.Sprintf("directory %q is empty (no shareable files)", cleanRoot),
		}
	}

	tmpDir, err := os.MkdirTemp("", "tg_dir_share_*")
	if err != nil {
		return nil, &ShareFileDeliveryResult{
			Path:   cleanRoot,
			Status: "failed",
			Error:  fmt.Sprintf("failed to create temporary archive directory: %v", err),
		}
	}

	zipName := rootBase + ".zip"
	zipPath := filepath.Join(tmpDir, zipName)
	outFile, err := os.Create(zipPath)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, &ShareFileDeliveryResult{
			Path:   cleanRoot,
			Status: "failed",
			Error:  fmt.Sprintf("failed to create archive %q: %v", zipPath, err),
		}
	}

	zw := zip.NewWriter(outFile)
	for _, fp := range filesToZip {
		if err := addFileToZip(zw, cleanRoot, rootBase, fp); err != nil {
			_ = zw.Close()
			_ = outFile.Close()
			_ = os.RemoveAll(tmpDir)
			return nil, &ShareFileDeliveryResult{
				Path:   cleanRoot,
				Status: "failed",
				Error:  fmt.Sprintf("failed adding %q to archive: %v", fp, err),
			}
		}
	}

	if err := zw.Close(); err != nil {
		_ = outFile.Close()
		_ = os.RemoveAll(tmpDir)
		return nil, &ShareFileDeliveryResult{
			Path:   cleanRoot,
			Status: "failed",
			Error:  fmt.Sprintf("failed to finalize archive %q: %v", zipPath, err),
		}
	}
	if err := outFile.Close(); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, &ShareFileDeliveryResult{
			Path:   cleanRoot,
			Status: "failed",
			Error:  fmt.Sprintf("failed to close archive %q: %v", zipPath, err),
		}
	}

	stat, err := os.Stat(zipPath)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, &ShareFileDeliveryResult{
			Path:   cleanRoot,
			Status: "failed",
			Error:  fmt.Sprintf("failed to stat archive %q: %v", zipPath, err),
		}
	}

	return &ShareFileItem{
		FilePath:   zipPath,
		FileName:   zipName,
		SizeBytes:  stat.Size(),
		SourcePath: cleanRoot,
		IsArchive:  true,
		FileCount:  len(filesToZip),
		CleanupDir: tmpDir,
	}, nil
}

func addFileToZip(zw *zip.Writer, cleanRoot, rootBase, filePath string) error {
	info, err := os.Stat(filePath)
	if err != nil {
		return err
	}
	hdr, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	relPath, err := filepath.Rel(cleanRoot, filePath)
	if err != nil {
		return err
	}
	hdr.Name = filepath.ToSlash(filepath.Join(rootBase, relPath))
	hdr.Method = zip.Deflate

	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = io.Copy(w, f)
	return err
}

func assignCaptions(items []ShareFileItem, customCaption string) {
	if len(items) == 0 {
		return
	}
	trimmed := strings.TrimSpace(customCaption)
	if len(items) == 1 {
		if trimmed != "" {
			items[0].Caption = trimmed
		} else if items[0].IsArchive {
			items[0].Caption = fmt.Sprintf("📦 %s (%d files, %s)", items[0].FileName, items[0].FileCount, formatShareBytes(items[0].SizeBytes))
		}
		return
	}

	for i := range items {
		if i == 0 && trimmed != "" {
			items[i].Caption = trimmed
		} else if items[i].IsArchive {
			items[i].Caption = fmt.Sprintf("📦 %s (%d files, %s)", items[i].FileName, items[i].FileCount, formatShareBytes(items[i].SizeBytes))
		} else if items[i].SourcePath != "" {
			items[i].Caption = fmt.Sprintf("📄 %s (%s)", items[i].FileName, formatShareBytes(items[i].SizeBytes))
		}
	}
}

func formatShareBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func summarizeIssues(issues []ShareFileDeliveryResult) string {
	var msgs []string
	for _, iss := range issues {
		if iss.Error != "" {
			msgs = append(msgs, iss.Error)
		}
	}
	return strings.Join(msgs, "; ")
}

func errorToolResult(msg string) *tools.ToolResult {
	return &tools.ToolResult{
		IsError:  true,
		ExitCode: 1,
		Stderr:   msg,
	}
}
