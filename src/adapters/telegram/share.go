package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"assistant/src/gateway"
	"assistant/src/tools/fs"
)

// TelegramSessionShareHandler dispatches validated files to a specific Telegram chat
// and returns synchronous per-file delivery confirmations from Telegram Bot API.
type TelegramSessionShareHandler struct {
	client BotClient
	chatID int64
}

// NewTelegramSessionShareHandler constructs a session-scoped Telegram file delivery handler.
func NewTelegramSessionShareHandler(client BotClient, chatID int64) *TelegramSessionShareHandler {
	return &TelegramSessionShareHandler{
		client: client,
		chatID: chatID,
	}
}

// ShareFiles uploads each ShareFileItem to Telegram sequentially, returning confirmed message IDs or errors.
func (h *TelegramSessionShareHandler) ShareFiles(ctx context.Context, items []fs.ShareFileItem) ([]fs.ShareFileDeliveryResult, error) {
	if h == nil || h.client == nil {
		return nil, fmt.Errorf("telegram share handler is not initialized")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	isLocalServer := h.isLocalBotAPIServer()
	const (
		cloudLimit = 50 * 1024 * 1024   // 50 MB
		localLimit = 2000 * 1024 * 1024 // 2 GB
	)

	results := make([]fs.ShareFileDeliveryResult, 0, len(items))
	var lastErr error

	for idx, item := range items {
		if err := ctx.Err(); err != nil {
			results = append(results, fs.ShareFileDeliveryResult{
				Path:       item.FilePath,
				FileName:   item.FileName,
				SizeBytes:  item.SizeBytes,
				Status:     "failed",
				SourcePath: item.SourcePath,
				IsArchive:  item.IsArchive,
				FileCount:  item.FileCount,
				Error:      fmt.Sprintf("upload cancelled: %v", err),
			})
			lastErr = err
			continue
		}

		if isLocalServer && item.SizeBytes > localLimit {
			err := fmt.Errorf("file size (%s) exceeds local Telegram Bot API 2000MB limit", formatBytes(item.SizeBytes))
			results = append(results, failedDeliveryResult(item, err))
			lastErr = err
			continue
		}
		if !isLocalServer && item.SizeBytes > cloudLimit {
			err := fmt.Errorf("file size (%s) exceeds Telegram Cloud Bot API 50MB limit (configure TELEGRAM_API_URL for up to 2GB)", formatBytes(item.SizeBytes))
			results = append(results, failedDeliveryResult(item, err))
			lastErr = err
			continue
		}

		_ = h.client.SendChatAction(ctx, h.chatID, "upload_document")

		sentMeta, err := h.client.SendDocumentWithConfirmation(ctx, h.chatID, item.FilePath, item.Caption)
		if err != nil {
			results = append(results, failedDeliveryResult(item, err))
			lastErr = err
			continue
		}

		msgID := 0
		fileID := ""
		if sentMeta != nil {
			msgID = sentMeta.MessageID
			fileID = sentMeta.FileID
		}

		results = append(results, fs.ShareFileDeliveryResult{
			Path:       item.FilePath,
			FileName:   item.FileName,
			SizeBytes:  item.SizeBytes,
			Status:     "sent",
			MessageID:  msgID,
			FileID:     fileID,
			SourcePath: item.SourcePath,
			IsArchive:  item.IsArchive,
			FileCount:  item.FileCount,
		})

		if idx < len(items)-1 {
			select {
			case <-time.After(100 * time.Millisecond):
			case <-ctx.Done():
			}
		}
	}

	return results, lastErr
}

func (h *TelegramSessionShareHandler) isLocalBotAPIServer() bool {
	hc, ok := h.client.(*HTTPBotClient)
	if !ok {
		return false
	}
	return !strings.Contains(strings.ToLower(hc.BaseURL()), "api.telegram.org")
}

func failedDeliveryResult(item fs.ShareFileItem, err error) fs.ShareFileDeliveryResult {
	return fs.ShareFileDeliveryResult{
		Path:       item.FilePath,
		FileName:   item.FileName,
		SizeBytes:  item.SizeBytes,
		Status:     "failed",
		SourcePath: item.SourcePath,
		IsArchive:  item.IsArchive,
		FileCount:  item.FileCount,
		Error:      err.Error(),
	}
}

// ExtractShareFileTargets inspects an fs_share_file tool result to determine whether
// Telegram delivery already completed synchronously or still requires fallback dispatch.
func ExtractShareFileTargets(res *gateway.ToolResultInfo) (bool, []fs.ShareFileItem) {
	if res == nil {
		return false, nil
	}

	if res.Output != "" {
		var payload struct {
			Status     string             `json:"status"`
			Dispatched bool               `json:"dispatched"`
			Path       string             `json:"path"`
			FileName   string             `json:"file_name"`
			SizeBytes  int64              `json:"size_bytes"`
			Caption    string             `json:"caption"`
			SourcePath string             `json:"source_path"`
			IsArchive  bool               `json:"is_archive"`
			FileCount  int                `json:"file_count"`
			Items      []fs.ShareFileItem `json:"items"`
		}
		if err := json.Unmarshal([]byte(res.Output), &payload); err == nil {
			if payload.Dispatched || payload.Status == "sent" || payload.Status == "partial" || payload.Status == "failed" {
				return true, nil
			}
			if len(payload.Items) > 0 {
				return false, payload.Items
			}
			if payload.Path != "" {
				return false, []fs.ShareFileItem{{
					FilePath:   payload.Path,
					FileName:   payload.FileName,
					SizeBytes:  payload.SizeBytes,
					Caption:    payload.Caption,
					SourcePath: payload.SourcePath,
					IsArchive:  payload.IsArchive,
					FileCount:  payload.FileCount,
				}}
			}
		}
	}

	if res.ArtifactPath != "" {
		return false, []fs.ShareFileItem{{
			FilePath: res.ArtifactPath,
			FileName: filepath.Base(res.ArtifactPath),
		}}
	}

	return false, nil
}

// ParseGetFileArgs parses /getfile arguments into directory mode flags and target paths.
// Supports quoted multi-file paths, glob patterns, --files/-f directory expansion,
// and unquoted single paths containing spaces.
func ParseGetFileArgs(args []string) (filesOnly bool, targets []string) {
	var rawParts []string
	for _, arg := range args {
		switch strings.ToLower(strings.TrimSpace(arg)) {
		case "--files", "-f":
			filesOnly = true
		default:
			rawParts = append(rawParts, arg)
		}
	}

	joined := strings.TrimSpace(strings.Join(rawParts, " "))
	if joined == "" {
		return filesOnly, nil
	}

	hasQuotes := strings.ContainsAny(joined, "\"'`")
	tokens := splitShellTokens(joined)
	if len(tokens) <= 1 {
		return filesOnly, tokens
	}

	// Preserve backwards compatibility for unquoted single paths with spaces (e.g. "My Report.pdf")
	if !hasQuotes {
		candidate := fs.NormalizeSharePath(joined)
		if candidate != "" {
			if _, err := os.Stat(candidate); err == nil {
				return filesOnly, []string{joined}
			}
		}
	}

	return filesOnly, tokens
}

func splitShellTokens(input string) []string {
	var tokens []string
	var cur strings.Builder
	var quoteChar rune
	inToken := false

	flush := func() {
		if inToken || cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
			inToken = false
		}
	}

	for _, r := range input {
		if quoteChar != 0 {
			if r == quoteChar {
				quoteChar = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}

		switch {
		case r == '"' || r == '\'' || r == '`':
			quoteChar = r
			inToken = true
		case unicode.IsSpace(r):
			flush()
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	flush()

	return tokens
}

// FormatShareSummaryHTML renders a concise Telegram HTML delivery confirmation report.
func FormatShareSummaryHTML(results []fs.ShareFileDeliveryResult) string {
	var sentCount, failedCount, skippedCount int
	for _, r := range results {
		switch r.Status {
		case "sent":
			sentCount++
		case "skipped":
			skippedCount++
		default:
			failedCount++
		}
	}

	var sb strings.Builder
	if sentCount > 0 && failedCount == 0 && skippedCount == 0 {
		sb.WriteString(fmt.Sprintf("✅ <b>Delivery Confirmed</b> (%d item(s) sent)\n", sentCount))
	} else if sentCount > 0 {
		sb.WriteString(fmt.Sprintf("⚠️ <b>Partial Delivery</b> (sent: %d, failed: %d, skipped: %d)\n", sentCount, failedCount, skippedCount))
	} else {
		sb.WriteString(fmt.Sprintf("❌ <b>Delivery Failed</b> (failed: %d, skipped: %d)\n", failedCount, skippedCount))
	}
	sb.WriteString("━━━━━━━━━━━━━━━━━━━━━━━━━━\n")

	for _, r := range results {
		name := r.FileName
		if name == "" && r.Path != "" {
			name = filepath.Base(r.Path)
		}
		switch r.Status {
		case "sent":
			extra := formatBytes(r.SizeBytes)
			if r.IsArchive && r.FileCount > 0 {
				extra = fmt.Sprintf("%d files, %s", r.FileCount, formatBytes(r.SizeBytes))
			}
			if r.MessageID > 0 {
				sb.WriteString(fmt.Sprintf("• ✅ <code>%s</code> (%s) — Msg #%d\n", escapeTelegramHTML(name), extra, r.MessageID))
			} else {
				sb.WriteString(fmt.Sprintf("• ✅ <code>%s</code> (%s)\n", escapeTelegramHTML(name), extra))
			}
		case "skipped":
			sb.WriteString(fmt.Sprintf("• ⚠️ <code>%s</code> — %s\n", escapeTelegramHTML(name), escapeTelegramHTML(r.Error)))
		default:
			sb.WriteString(fmt.Sprintf("• ❌ <code>%s</code> — %s\n", escapeTelegramHTML(name), escapeTelegramHTML(r.Error)))
		}
	}

	return strings.TrimSpace(sb.String())
}

func formatBytes(bytes int64) string {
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
