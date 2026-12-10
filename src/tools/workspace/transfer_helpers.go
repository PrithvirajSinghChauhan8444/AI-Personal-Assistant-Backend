package workspace

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"

	"assistant/src/tools"
)

const maxGmailAttachmentTotalBytes = 25 * 1024 * 1024

type rfc822MessageSpec struct {
	To              string
	Subject         string
	Body            string
	ExtraHeaders    map[string]string
	AttachmentPaths []string
}

type gmailRawPostSpec struct {
	Account      string
	Endpoint     string
	Payload      any
	LongTransfer bool
}

func errorToolResult(msg string) *tools.ToolResult {
	return &tools.ToolResult{
		IsError:  true,
		ExitCode: 1,
		Stderr:   msg,
	}
}

func jsonToolResult(payload any) (*tools.ToolResult, error) {
	out, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return errorToolResult(fmt.Sprintf("failed marshaling tool output: %v", err)), nil
	}
	return &tools.ToolResult{Stdout: string(out)}, nil
}

func clampPageLimit(limit, defaultLimit, maxLimit int) int {
	if limit <= 0 {
		return defaultLimit
	}
	if limit > maxLimit {
		return maxLimit
	}
	return limit
}

func decodeJSONResponse(resp *http.Response, service string, target any) error {
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("%s", readAPIError(resp, service))
	}
	if target == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("failed decoding %s response: %w", service, err)
	}
	return nil
}

func postGmailRawMessage(ctx context.Context, client *GoogleClient, spec gmailRawPostSpec) ([]byte, error) {
	payloadBytes, err := json.Marshal(spec.Payload)
	if err != nil {
		return nil, fmt.Errorf("failed marshaling Gmail payload: %w", err)
	}

	resp, err := client.DoAuthorizedRawRequest(ctx, spec.Account, http.MethodPost, spec.Endpoint, AuthorizedRequestOptions{
		Headers: map[string]string{
			"Content-Type": "application/json",
			"Accept":       "application/json",
		},
		Body:                  bytes.NewReader(payloadBytes),
		ExplicitContentLength: int64Ptr(int64(len(payloadBytes))),
		LongTransfer:          spec.LongTransfer,
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("Gmail API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}
	return bodyBytes, nil
}

func expandLocalPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("file path cannot be empty")
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to resolve home directory: %w", err)
		}
		if trimmed == "~" {
			return home, nil
		}
		trimmed = filepath.Join(home, trimmed[2:])
	}
	abs, err := filepath.Abs(filepath.Clean(trimmed))
	if err != nil {
		return "", fmt.Errorf("failed to resolve absolute path for %q: %w", raw, err)
	}
	return abs, nil
}

func resolveSystemDownloadsDir(baseOverride string, subparts ...string) (string, error) {
	var base string
	if strings.TrimSpace(baseOverride) != "" {
		resolved, err := expandLocalPath(baseOverride)
		if err != nil {
			return "", err
		}
		base = resolved
	} else if xdg := strings.TrimSpace(os.Getenv("XDG_DOWNLOAD_DIR")); xdg != "" {
		if strings.Contains(xdg, "$HOME") {
			if home, err := os.UserHomeDir(); err == nil {
				xdg = strings.ReplaceAll(xdg, "$HOME", home)
			}
		}
		resolved, err := expandLocalPath(xdg)
		if err == nil {
			base = resolved
		}
	}
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to resolve home directory for system Downloads: %w", err)
		}
		base = filepath.Join(home, "Downloads")
	}

	parts := append([]string{base}, subparts...)
	target := filepath.Join(parts...)
	if err := os.MkdirAll(target, 0755); err != nil {
		return "", fmt.Errorf("failed to create downloads directory %q: %w", target, err)
	}
	return target, nil
}

func sanitizeDownloadFilename(name, fallback string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	base := filepath.Base(cleaned)
	if base == "" || base == "." || base == ".." || base == "/" {
		return fallback
	}
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, base)
}

func ensureUniqueFilePath(candidate string) string {
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	dir := filepath.Dir(candidate)
	base := filepath.Base(candidate)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 10000; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
	return candidate
}

// resolveDestinationFilePath resolves a destination file path, applying collision-free naming
// whenever the target is a directory or the default download folder.
func resolveDestinationFilePath(destPath, defaultDir, defaultFilename string) (string, error) {
	safeName := sanitizeDownloadFilename(defaultFilename, "downloaded_file")
	target := strings.TrimSpace(destPath)
	if target == "" {
		baseDir, err := expandLocalPath(defaultDir)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(baseDir, 0755); err != nil {
			return "", fmt.Errorf("failed to create destination directory %q: %w", baseDir, err)
		}
		return ensureUniqueFilePath(filepath.Join(baseDir, safeName)), nil
	}

	expanded, err := expandLocalPath(target)
	if err != nil {
		return "", err
	}

	info, statErr := os.Stat(expanded)
	if (statErr == nil && info.IsDir()) || strings.HasSuffix(target, "/") || strings.HasSuffix(target, string(filepath.Separator)) {
		if err := os.MkdirAll(expanded, 0755); err != nil {
			return "", fmt.Errorf("failed to create destination directory %q: %w", expanded, err)
		}
		return ensureUniqueFilePath(filepath.Join(expanded, safeName)), nil
	}

	if err := os.MkdirAll(filepath.Dir(expanded), 0755); err != nil {
		return "", fmt.Errorf("failed to create parent directory for %q: %w", expanded, err)
	}
	return expanded, nil
}

func ensureExtension(path, ext string, forceAppend bool) string {
	if ext == "" || strings.HasSuffix(strings.ToLower(path), strings.ToLower(ext)) {
		return path
	}
	if forceAppend || filepath.Ext(path) == "" {
		return path + ext
	}
	return path
}

func atomicWriteFromReader(destPath string, src io.Reader) (int64, error) {
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return 0, fmt.Errorf("failed to create destination directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".tmp_ws_*")
	if err != nil {
		return 0, fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	written, copyErr := io.Copy(tmp, src)
	closeErr := tmp.Close()
	if copyErr != nil {
		return 0, fmt.Errorf("failed writing downloaded data: %w", copyErr)
	}
	if closeErr != nil {
		return 0, fmt.Errorf("failed closing temp file: %w", closeErr)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return 0, fmt.Errorf("failed finalizing file %q: %w", destPath, err)
	}
	return written, nil
}

func readAPIError(resp *http.Response, service string) string {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	return fmt.Sprintf("%s API error (%d): %s", service, resp.StatusCode, strings.TrimSpace(string(body)))
}

func formatByteSize(sizeBytes int64) string {
	if sizeBytes < 0 {
		return "0 B"
	}
	val := float64(sizeBytes)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	for _, unit := range units {
		if val < 1024.0 || unit == "TB" {
			if unit == "B" {
				return fmt.Sprintf("%d B", sizeBytes)
			}
			return fmt.Sprintf("%.2f %s", val, unit)
		}
		val /= 1024.0
	}
	return fmt.Sprintf("%d B", sizeBytes)
}

func detectFileMimeType(path string, sample []byte) string {
	if extType := mime.TypeByExtension(filepath.Ext(path)); extType != "" {
		return extType
	}
	if len(sample) > 0 {
		return http.DetectContentType(sample)
	}
	return "application/octet-stream"
}

func sanitizeEmailHeaderValue(raw string) string {
	replacer := strings.NewReplacer("\r", " ", "\n", " ")
	return strings.TrimSpace(replacer.Replace(raw))
}

func buildRFC822Message(spec rfc822MessageSpec) ([]byte, error) {
	cleanPaths := filterNonEmptyStrings(spec.AttachmentPaths)

	var buf bytes.Buffer
	buf.WriteString(fmt.Sprintf("To: %s\r\n", sanitizeEmailHeaderValue(spec.To)))
	encodedSubject := mime.QEncoding.Encode("utf-8", sanitizeEmailHeaderValue(spec.Subject))
	buf.WriteString(fmt.Sprintf("Subject: %s\r\n", encodedSubject))
	for k, v := range spec.ExtraHeaders {
		cleanKey := sanitizeEmailHeaderValue(k)
		cleanVal := sanitizeEmailHeaderValue(v)
		if cleanKey != "" && cleanVal != "" {
			buf.WriteString(fmt.Sprintf("%s: %s\r\n", cleanKey, cleanVal))
		}
	}
	buf.WriteString("MIME-Version: 1.0\r\n")

	if len(cleanPaths) == 0 {
		buf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n\r\n")
		buf.WriteString(spec.Body)
		return buf.Bytes(), nil
	}

	return writeMultipartEmail(&buf, spec.Body, cleanPaths)
}

func filterNonEmptyStrings(items []string) []string {
	var out []string
	for _, item := range items {
		if strings.TrimSpace(item) != "" {
			out = append(out, item)
		}
	}
	return out
}

func writeMultipartEmail(buf *bytes.Buffer, body string, attachmentPaths []string) ([]byte, error) {
	writer := multipart.NewWriter(buf)
	buf.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=%q\r\n\r\n", writer.Boundary()))

	textHeader := make(textproto.MIMEHeader)
	textHeader.Set("Content-Type", "text/plain; charset=UTF-8")
	textPart, err := writer.CreatePart(textHeader)
	if err != nil {
		return nil, fmt.Errorf("failed to create text MIME part: %w", err)
	}
	if _, err := textPart.Write([]byte(body)); err != nil {
		return nil, fmt.Errorf("failed writing email body MIME part: %w", err)
	}

	var totalSize int64
	for _, rawPath := range attachmentPaths {
		resolved, info, err := validateLocalAttachmentFile(rawPath)
		if err != nil {
			return nil, err
		}
		totalSize += info.Size()
		if totalSize > maxGmailAttachmentTotalBytes {
			return nil, fmt.Errorf("total attachment size exceeds Gmail 25 MB limit")
		}

		fileBytes, err := os.ReadFile(resolved)
		if err != nil {
			return nil, fmt.Errorf("failed reading attachment %q: %w", rawPath, err)
		}
		if err := writeBase64AttachmentPart(writer, filepath.Base(resolved), fileBytes); err != nil {
			return nil, err
		}
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("failed finalizing multipart email: %w", err)
	}
	return buf.Bytes(), nil
}

func validateLocalAttachmentFile(rawPath string) (string, os.FileInfo, error) {
	resolved, err := expandLocalPath(rawPath)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", nil, fmt.Errorf("attachment %q not accessible: %w", rawPath, err)
	}
	if info.IsDir() {
		return "", nil, fmt.Errorf("attachment %q is a directory, not a file", rawPath)
	}
	return resolved, info, nil
}

func writeBase64AttachmentPart(writer *multipart.Writer, filename string, data []byte) error {
	safeName := sanitizeDownloadFilename(filename, "attachment.bin")
	sample := data
	if len(sample) > 512 {
		sample = sample[:512]
	}
	mimeType := detectFileMimeType(safeName, sample)

	header := make(textproto.MIMEHeader)
	header.Set("Content-Type", fmt.Sprintf("%s; name=%q", mimeType, safeName))
	header.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", safeName))
	header.Set("Content-Transfer-Encoding", "base64")

	part, err := writer.CreatePart(header)
	if err != nil {
		return fmt.Errorf("failed creating attachment part for %q: %w", safeName, err)
	}

	encoded := base64.StdEncoding.EncodeToString(data)
	for i := 0; i < len(encoded); i += 76 {
		end := i + 76
		if end > len(encoded) {
			end = len(encoded)
		}
		if _, err := part.Write([]byte(encoded[i:end] + "\r\n")); err != nil {
			return fmt.Errorf("failed writing attachment %q: %w", safeName, err)
		}
	}
	return nil
}
