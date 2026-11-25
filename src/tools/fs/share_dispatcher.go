package fs

import (
	"context"
	"os"
	"sync"
)

// ShareFileItem represents a validated local file (or packaged directory archive) ready for chat delivery.
type ShareFileItem struct {
	FilePath   string `json:"path"`
	FileName   string `json:"file_name"`
	SizeBytes  int64  `json:"size_bytes"`
	Caption    string `json:"caption,omitempty"`
	SourcePath string `json:"source_path,omitempty"`
	IsArchive  bool   `json:"is_archive,omitempty"`
	FileCount  int    `json:"file_count,omitempty"`
	CleanupDir string `json:"-"`
}

// ShareFileDeliveryResult reports the confirmed outcome of delivering an item to the active chat channel.
type ShareFileDeliveryResult struct {
	Path       string `json:"path"`
	FileName   string `json:"file_name"`
	SizeBytes  int64  `json:"size_bytes"`
	Status     string `json:"status"` // "sent", "failed", "skipped"
	MessageID  int    `json:"message_id,omitempty"`
	FileID     string `json:"file_id,omitempty"`
	SourcePath string `json:"source_path,omitempty"`
	IsArchive  bool   `json:"is_archive,omitempty"`
	FileCount  int    `json:"file_count,omitempty"`
	Error      string `json:"error,omitempty"`
}

// SessionShareHandler delivers validated file items directly to an active chat session
// and returns per-item delivery confirmations synchronously.
type SessionShareHandler interface {
	ShareFiles(ctx context.Context, items []ShareFileItem) ([]ShareFileDeliveryResult, error)
}

var (
	shareHandlersMu sync.RWMutex
	shareHandlers   = make(map[string]SessionShareHandler)
)

// RegisterSessionShareHandler binds a synchronous file delivery handler to a session ID.
func RegisterSessionShareHandler(sessionID string, handler SessionShareHandler) {
	if sessionID == "" || handler == nil {
		return
	}
	shareHandlersMu.Lock()
	defer shareHandlersMu.Unlock()
	shareHandlers[sessionID] = handler
}

// UnregisterSessionShareHandler removes any registered file delivery handler for sessionID.
func UnregisterSessionShareHandler(sessionID string) {
	if sessionID == "" {
		return
	}
	shareHandlersMu.Lock()
	defer shareHandlersMu.Unlock()
	delete(shareHandlers, sessionID)
}

// GetSessionShareHandler looks up the active file delivery handler for sessionID.
func GetSessionShareHandler(sessionID string) (SessionShareHandler, bool) {
	if sessionID == "" {
		return nil, false
	}
	shareHandlersMu.RLock()
	defer shareHandlersMu.RUnlock()
	handler, ok := shareHandlers[sessionID]
	return handler, ok
}

// CleanupShareItems removes any temporary directories created during directory packaging.
func CleanupShareItems(items []ShareFileItem) {
	seen := make(map[string]bool)
	for _, item := range items {
		if item.CleanupDir == "" || seen[item.CleanupDir] {
			continue
		}
		seen[item.CleanupDir] = true
		_ = os.RemoveAll(item.CleanupDir)
	}
}
