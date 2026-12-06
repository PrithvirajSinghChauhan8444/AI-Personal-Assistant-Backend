package fs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"assistant/src/tools"
)

const maxMediaReadBytes = 25 * 1024 * 1024

// MediaReadArgs defines arguments for the unified media_read tool.
type MediaReadArgs struct {
	Source string `json:"source,omitempty"`
	Path   string `json:"path,omitempty"`
}

// MediaReadTool loads images, audio, video, or PDF media from disk or the system clipboard
// and attaches them as multimodal ToolResult attachments for direct model inspection.
type MediaReadTool struct{}

// NewMediaReadTool constructs a MediaReadTool instance.
func NewMediaReadTool() *MediaReadTool {
	return &MediaReadTool{}
}

func (t *MediaReadTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "media_read",
		Category:           "filesystem",
		Description:        "Unified tool to read media (images, screenshots, audio, video, PDFs) from a local file path or the system clipboard and attach it directly to the model for visual/multimodal analysis.",
		ParameterSchema:    `{"type":"object","properties":{"source":{"type":"string","enum":["auto","file","clipboard"],"description":"Where to read media from. 'auto' (default) reads from 'path' if provided, otherwise checks the system clipboard."},"path":{"type":"string","description":"Path to the local media file (supports ~/ expansion). Required when source='file'."}}}`,
		PromptUsageTip:     "Use media_read instead of writing Python OCR/API scripts whenever you need to inspect an image, screenshot, or clipboard image.",
		Risk:               tools.RiskLow,
		RequiredCapability: "fs:read",
	}
}

func (t *MediaReadTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	var args MediaReadArgs
	if strings.TrimSpace(argsJSON) != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return errResult("invalid arguments for media_read: %v", err), nil
		}
	}

	source := strings.ToLower(strings.TrimSpace(args.Source))
	cleanPath := strings.TrimSpace(args.Path)
	if source == "" || source == "auto" {
		if cleanPath != "" {
			source = "file"
		} else {
			source = "clipboard"
		}
	}

	switch source {
	case "file":
		if cleanPath == "" {
			return errResult("path is required when source is 'file'"), nil
		}
		return t.readFromFile(cleanPath)
	case "clipboard":
		return t.readFromClipboard(ctx)
	default:
		return errResult("unsupported source %q: expected 'auto', 'file', or 'clipboard'", source), nil
	}
}

func (t *MediaReadTool) readFromFile(rawPath string) (*tools.ToolResult, error) {
	resolved, err := expandHomePath(rawPath)
	if err != nil {
		return errResult("cannot resolve path: %v", err), nil
	}
	absPath, err := filepath.Abs(resolved)
	if err != nil {
		return errResult("cannot resolve absolute path: %v", err), nil
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return errResult("media file not found: %s", absPath), nil
	}
	if info.IsDir() {
		return errResult("path is a directory, not a media file: %s", absPath), nil
	}
	if info.Size() == 0 {
		return errResult("media file is empty: %s", absPath), nil
	}
	if info.Size() > maxMediaReadBytes {
		return errResult("media file exceeds %d MB limit (%d bytes): %s", maxMediaReadBytes/(1024*1024), info.Size(), absPath), nil
	}

	mimeType, err := detectFileMimeType(absPath)
	if err != nil {
		return errResult("failed to inspect media file: %v", err), nil
	}
	if !isSupportedMediaMime(mimeType) {
		return errResult("file %s has unsupported media type %q (use fs_read or doc_parse for text/documents)", absPath, mimeType), nil
	}

	return buildMediaSuccessResult("file", absPath, mimeType, info.Size()), nil
}

func (t *MediaReadTool) readFromClipboard(ctx context.Context) (*tools.ToolResult, error) {
	execCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	type clipboardBackend struct {
		name      string
		listArgs  []string
		pasteArgs func(mime string) []string
	}

	backends := []clipboardBackend{
		{
			name:     "wl-paste",
			listArgs: []string{"--list-types"},
			pasteArgs: func(mime string) []string {
				return []string{"-t", mime}
			},
		},
		{
			name:     "xclip",
			listArgs: []string{"-selection", "clipboard", "-o", "-t", "TARGETS"},
			pasteArgs: func(mime string) []string {
				return []string{"-selection", "clipboard", "-o", "-t", mime}
			},
		},
	}

	var availableTypes []string
	var lastErr string

	for _, backend := range backends {
		if _, err := exec.LookPath(backend.name); err != nil {
			continue
		}
		listOut, err := exec.CommandContext(execCtx, backend.name, backend.listArgs...).Output()
		if err != nil {
			lastErr = fmt.Sprintf("%s --list-types failed: %v", backend.name, err)
			continue
		}
		availableTypes = parseClipboardMimeTypes(string(listOut))
		chosenMime := selectPreferredImageMime(availableTypes)
		if chosenMime == "" {
			continue
		}

		data, err := exec.CommandContext(execCtx, backend.name, backend.pasteArgs(chosenMime)...).Output()
		if err != nil || len(data) == 0 {
			lastErr = fmt.Sprintf("%s failed to read %s: %v", backend.name, chosenMime, err)
			continue
		}
		if len(data) > maxMediaReadBytes {
			return errResult("clipboard media exceeds %d MB limit (%d bytes)", maxMediaReadBytes/(1024*1024), len(data)), nil
		}

		savedPath, err := saveTempMedia(data, chosenMime)
		if err != nil {
			return errResult("failed to stage clipboard media: %v", err), nil
		}
		return buildMediaSuccessResult("clipboard", savedPath, chosenMime, int64(len(data))), nil
	}

	if len(availableTypes) > 0 {
		return errResult("no image found in clipboard (available types: %s). Use sys_clipboard_paste for text.", strings.Join(availableTypes, ", ")), nil
	}
	if lastErr != "" {
		return errResult("failed to read media from clipboard: %s", lastErr), nil
	}
	return errResult("clipboard media read failed: neither wl-paste nor xclip is available or clipboard is empty"), nil
}

func buildMediaSuccessResult(source, filePath, mimeType string, sizeBytes int64) *tools.ToolResult {
	filename := filepath.Base(filePath)
	return &tools.ToolResult{
		Stdout:       fmt.Sprintf("Loaded media from %s: %s (mime_type=%s, size=%d bytes). Attached for multimodal analysis.", source, filePath, mimeType, sizeBytes),
		ArtifactPath: filePath,
		Attachments: []tools.MediaAttachment{
			{
				Path:     filePath,
				MimeType: mimeType,
				Filename: filename,
			},
		},
	}
}

func errResult(format string, args ...any) *tools.ToolResult {
	return &tools.ToolResult{
		IsError:  true,
		ExitCode: 1,
		Stderr:   fmt.Sprintf(format, args...),
	}
}

func expandHomePath(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if p == "~" {
			return home, nil
		}
		return filepath.Join(home, p[2:]), nil
	}
	return p, nil
}

var extToMime = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
	".bmp":  "image/bmp",
	".svg":  "image/svg+xml",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".ogg":  "audio/ogg",
	".flac": "audio/flac",
	".m4a":  "audio/mp4",
	".aac":  "audio/aac",
	".opus": "audio/opus",
	".mp4":  "video/mp4",
	".webm": "video/webm",
	".mov":  "video/quicktime",
	".mkv":  "video/x-matroska",
	".pdf":  "application/pdf",
}

func detectFileMimeType(path string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if mime, ok := extToMime[ext]; ok {
		return mime, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	buf := make([]byte, 512)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return "", err
	}
	detected := http.DetectContentType(buf[:n])
	return strings.Split(detected, ";")[0], nil
}

func isSupportedMediaMime(mime string) bool {
	return strings.HasPrefix(mime, "image/") ||
		strings.HasPrefix(mime, "audio/") ||
		strings.HasPrefix(mime, "video/") ||
		mime == "application/pdf"
}

func parseClipboardMimeTypes(raw string) []string {
	var out []string
	seen := make(map[string]struct{})
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

func selectPreferredImageMime(types []string) string {
	preferred := []string{"image/png", "image/jpeg", "image/webp", "image/gif"}
	typeSet := make(map[string]struct{}, len(types))
	for _, t := range types {
		typeSet[strings.ToLower(t)] = struct{}{}
	}
	for _, p := range preferred {
		if _, ok := typeSet[p]; ok {
			return p
		}
	}
	for _, t := range types {
		if strings.HasPrefix(strings.ToLower(t), "image/") {
			return t
		}
	}
	return ""
}

func saveTempMedia(data []byte, mimeType string) (string, error) {
	ext := ".bin"
	switch strings.ToLower(mimeType) {
	case "image/png":
		ext = ".png"
	case "image/jpeg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	default:
		if strings.HasPrefix(mimeType, "image/") {
			ext = "." + strings.TrimPrefix(strings.ToLower(mimeType), "image/")
		}
	}

	tmpFile, err := os.CreateTemp("", "clipboard_media_*"+ext)
	if err != nil {
		return "", err
	}
	defer tmpFile.Close()

	if _, err := bytes.NewReader(data).WriteTo(tmpFile); err != nil {
		return "", err
	}
	return tmpFile.Name(), nil
}
