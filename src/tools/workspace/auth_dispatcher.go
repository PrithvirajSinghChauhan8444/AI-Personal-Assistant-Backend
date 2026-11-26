package workspace

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// AuthNotification encapsulates details about an in-flight OAuth authorization request.
type AuthNotification struct {
	Account   string `json:"account"`
	AuthURL   string `json:"auth_url"`
	Port      int    `json:"port"`
	TokenDest string `json:"token_dest"`
}

// SessionAuthHandler defines callbacks invoked during the lifecycle of an OAuth authentication flow.
type SessionAuthHandler interface {
	OnAuthRequired(ctx context.Context, notif AuthNotification) error
	OnAuthSuccess(ctx context.Context, account string) error
	OnAuthFailed(ctx context.Context, account string, err error) error
}

var (
	authHandlersMu     sync.RWMutex
	authHandlers       = make(map[string]SessionAuthHandler)
	globalAuthHandlers []SessionAuthHandler

	pendingAuthsMu sync.RWMutex
	pendingAuths   = make(map[string]AuthNotification)
)

// RegisterSessionAuthHandler binds an auth handler to a session ID.
func RegisterSessionAuthHandler(sessionID string, handler SessionAuthHandler) {
	if sessionID == "" || handler == nil {
		return
	}
	authHandlersMu.Lock()
	defer authHandlersMu.Unlock()
	authHandlers[sessionID] = handler
}

// UnregisterSessionAuthHandler removes any auth handler for sessionID.
func UnregisterSessionAuthHandler(sessionID string) {
	if sessionID == "" {
		return
	}
	authHandlersMu.Lock()
	defer authHandlersMu.Unlock()
	delete(authHandlers, sessionID)

	pendingAuthsMu.Lock()
	delete(pendingAuths, sessionID)
	pendingAuthsMu.Unlock()
}

// GetSessionAuthHandler retrieves the handler registered for sessionID, if any.
func GetSessionAuthHandler(sessionID string) (SessionAuthHandler, bool) {
	authHandlersMu.RLock()
	defer authHandlersMu.RUnlock()
	h, ok := authHandlers[sessionID]
	return h, ok
}

// RegisterGlobalAuthHandler registers a handler that receives all auth notifications across all sessions.
func RegisterGlobalAuthHandler(handler SessionAuthHandler) {
	if handler == nil {
		return
	}
	authHandlersMu.Lock()
	defer authHandlersMu.Unlock()
	globalAuthHandlers = append(globalAuthHandlers, handler)
}

// NotifyAuthRequired dispatches OnAuthRequired to the session's handler and global handlers.
func NotifyAuthRequired(ctx context.Context, sessionID string, notif AuthNotification) {
	if sessionID != "" {
		pendingAuthsMu.Lock()
		pendingAuths[sessionID] = notif
		pendingAuthsMu.Unlock()
	}

	authHandlersMu.RLock()
	var targets []SessionAuthHandler
	if sessionID != "" {
		if h, ok := authHandlers[sessionID]; ok {
			targets = append(targets, h)
		}
	}
	targets = append(targets, globalAuthHandlers...)
	authHandlersMu.RUnlock()

	for _, h := range targets {
		_ = h.OnAuthRequired(ctx, notif)
	}
}

// NotifyAuthSuccess dispatches OnAuthSuccess to handlers.
func NotifyAuthSuccess(ctx context.Context, sessionID string, account string) {
	if sessionID != "" {
		pendingAuthsMu.Lock()
		delete(pendingAuths, sessionID)
		pendingAuthsMu.Unlock()
	}

	authHandlersMu.RLock()
	var targets []SessionAuthHandler
	if sessionID != "" {
		if h, ok := authHandlers[sessionID]; ok {
			targets = append(targets, h)
		}
	}
	targets = append(targets, globalAuthHandlers...)
	authHandlersMu.RUnlock()

	for _, h := range targets {
		_ = h.OnAuthSuccess(ctx, account)
	}
}

// NotifyAuthFailed dispatches OnAuthFailed to handlers.
func NotifyAuthFailed(ctx context.Context, sessionID string, account string, err error) {
	if sessionID != "" {
		pendingAuthsMu.Lock()
		delete(pendingAuths, sessionID)
		pendingAuthsMu.Unlock()
	}

	authHandlersMu.RLock()
	var targets []SessionAuthHandler
	if sessionID != "" {
		if h, ok := authHandlers[sessionID]; ok {
			targets = append(targets, h)
		}
	}
	targets = append(targets, globalAuthHandlers...)
	authHandlersMu.RUnlock()

	for _, h := range targets {
		_ = h.OnAuthFailed(ctx, account, err)
	}
}

// GetPendingAuth returns the active AuthNotification for a session, if any.
func GetPendingAuth(sessionID string) (AuthNotification, bool) {
	pendingAuthsMu.RLock()
	defer pendingAuthsMu.RUnlock()
	n, ok := pendingAuths[sessionID]
	return n, ok
}

// ForwardOAuthCallback sends an HTTP GET request to the local callback listener
// with the provided query string or redirect URL to complete token exchange.
func ForwardOAuthCallback(port int, rawInput string) error {
	if port <= 0 {
		return fmt.Errorf("invalid port: %d", port)
	}

	trimmed := strings.TrimSpace(rawInput)
	var queryStr string

	if strings.Contains(trimmed, "?") {
		// Full URL provided (e.g. http://localhost:9915/?state=...&code=...)
		parts := strings.SplitN(trimmed, "?", 2)
		queryStr = parts[1]
	} else if strings.Contains(trimmed, "=") {
		// Query string or param provided (e.g. code=... or state=...&code=...)
		queryStr = trimmed
	} else {
		// Raw code provided (e.g. 4/0A...)
		queryStr = "code=" + url.QueryEscape(trimmed)
	}

	targetURL := fmt.Sprintf("http://127.0.0.1:%d/?%s", port, queryStr)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(targetURL)
	if err != nil {
		return fmt.Errorf("failed to forward callback to local listener: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("local server returned status %d", resp.StatusCode)
	}
	return nil
}
