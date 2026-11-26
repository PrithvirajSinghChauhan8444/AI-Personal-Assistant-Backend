package telegram

import (
	"context"
	"fmt"
	"sync"
	"time"

	"assistant/src/gateway"
	"assistant/src/orchestrator/session"

	"github.com/google/uuid"
)

// SessionManager manages per-chat sessions, HITL pending states, and authorization whitelisting.
type SessionManager struct {
	mu             sync.RWMutex
	allowedUsers   map[int64]bool
	sessions       map[int64]string
	lastActivity   map[int64]time.Time
	pendingHITL    map[int64]string
	store          session.Store
	sessionTimeout time.Duration
}

// NewSessionManager initializes a thread-safe SessionManager with default timeout.
func NewSessionManager(allowedIDs []int64) *SessionManager {
	return NewSessionManagerWithStore(allowedIDs, nil, DefaultSessionTimeout)
}

// NewSessionManagerWithStore initializes a thread-safe SessionManager backed by optional persistent store and session timeout.
func NewSessionManagerWithStore(allowedIDs []int64, store session.Store, timeout time.Duration) *SessionManager {
	whitelist := make(map[int64]bool, len(allowedIDs))
	for _, id := range allowedIDs {
		whitelist[id] = true
	}
	if timeout <= 0 {
		timeout = DefaultSessionTimeout
	}
	return &SessionManager{
		allowedUsers:   whitelist,
		sessions:       make(map[int64]string),
		lastActivity:   make(map[int64]time.Time),
		pendingHITL:    make(map[int64]string),
		store:          store,
		sessionTimeout: timeout,
	}
}

// IsAuthorized verifies if the user is in the configured authorization whitelist.
// If the whitelist is completely empty, all users are denied for security.
func (sm *SessionManager) IsAuthorized(userID int64) bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	if len(sm.allowedUsers) == 0 {
		return false
	}
	return sm.allowedUsers[userID]
}

// GetOrCreateSession retrieves the active session ID for a chat, generating a fresh unique one if missing or expired.
func (sm *SessionManager) GetOrCreateSession(chatID int64) string {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now().UTC()

	// 1. Check in-memory session and inactivity expiration
	if sessID, exists := sm.sessions[chatID]; exists && sessID != "" {
		lastActive, hasActive := sm.lastActivity[chatID]
		if hasActive && sm.sessionTimeout > 0 && now.Sub(lastActive) > sm.sessionTimeout {
			// Session expired due to inactivity -> start fresh session
			newSessID := sm.newSessionID(chatID)
			sm.sessions[chatID] = newSessID
			sm.lastActivity[chatID] = now
			delete(sm.pendingHITL, chatID)
			return newSessID
		}
		sm.lastActivity[chatID] = now
		return sessID
	}

	// 2. Query persistent store if available to resume recently active session across server restarts
	if sm.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		latest, err := sm.store.GetLatestSessionForUser(ctx, fmt.Sprintf("telegram:%d", chatID), gateway.ClientTypeTelegram)
		cancel()
		if err == nil && latest != nil && latest.SessionID != "" {
			legacyID := fmt.Sprintf("tg_chat_%d", chatID)
			// Do not resume ancient legacy unversioned sessions, and verify within timeout
			if latest.SessionID != legacyID {
				if sm.sessionTimeout <= 0 || now.Sub(latest.UpdatedAt) <= sm.sessionTimeout {
					sm.sessions[chatID] = latest.SessionID
					sm.lastActivity[chatID] = now
					return latest.SessionID
				}
			}
		}
	}

	// 3. Fallback: generate a fresh unique session ID
	newSessID := sm.newSessionID(chatID)
	sm.sessions[chatID] = newSessID
	sm.lastActivity[chatID] = now
	delete(sm.pendingHITL, chatID)
	return newSessID
}

// ResetSession generates and binds a fresh session ID for the given chat ID.
func (sm *SessionManager) ResetSession(chatID int64) string {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	newSessID := sm.newSessionID(chatID)
	sm.sessions[chatID] = newSessID
	sm.lastActivity[chatID] = time.Now().UTC()
	delete(sm.pendingHITL, chatID)
	return newSessID
}

func (sm *SessionManager) newSessionID(chatID int64) string {
	return fmt.Sprintf("tg_chat_%d_%s", chatID, uuid.NewString()[:8])
}

// SetPendingHITL binds an in-flight HITL request ID to a chat ID.
func (sm *SessionManager) SetPendingHITL(chatID int64, requestID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.pendingHITL[chatID] = requestID
}

// GetPendingHITL returns the in-flight HITL request ID for a chat ID, if one exists.
func (sm *SessionManager) GetPendingHITL(chatID int64) (string, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	reqID, ok := sm.pendingHITL[chatID]
	return reqID, ok
}

// ClearPendingHITL removes the pending HITL state for a chat.
func (sm *SessionManager) ClearPendingHITL(chatID int64) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	delete(sm.pendingHITL, chatID)
}
