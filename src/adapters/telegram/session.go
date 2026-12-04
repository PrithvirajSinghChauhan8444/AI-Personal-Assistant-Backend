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
	allowedOrder   []int64
	sessions       map[int64]string
	topicSessions  map[string]string
	sessionOwners  map[string]chatTopicRef
	lastActivity   map[int64]time.Time
	topicActivity  map[string]time.Time
	pendingHITL    map[int64]string
	pendingQuotas  map[string]*PendingQuotaFallback
	voiceChats     map[string]bool
	lastChatID     int64
	lastThreadID   int
	store          session.Store
	sessionTimeout time.Duration
}

type chatTopicRef struct {
	chatID   int64
	threadID int
}

func chatTopicKey(chatID int64, threadID int) string {
	return fmt.Sprintf("%d:%d", chatID, threadID)
}

// NewSessionManager initializes a thread-safe SessionManager with default timeout.
func NewSessionManager(allowedIDs []int64) *SessionManager {
	return NewSessionManagerWithStore(allowedIDs, nil, DefaultSessionTimeout)
}

// NewSessionManagerWithStore initializes a thread-safe SessionManager backed by optional persistent store and session timeout.
func NewSessionManagerWithStore(allowedIDs []int64, store session.Store, timeout time.Duration) *SessionManager {
	whitelist := make(map[int64]bool, len(allowedIDs))
	allowedOrder := make([]int64, 0, len(allowedIDs))
	for _, id := range allowedIDs {
		if !whitelist[id] {
			whitelist[id] = true
			allowedOrder = append(allowedOrder, id)
		}
	}
	if timeout <= 0 {
		timeout = DefaultSessionTimeout
	}
	return &SessionManager{
		allowedUsers:   whitelist,
		allowedOrder:   allowedOrder,
		sessions:       make(map[int64]string),
		topicSessions:  make(map[string]string),
		sessionOwners:  make(map[string]chatTopicRef),
		lastActivity:   make(map[int64]time.Time),
		topicActivity:  make(map[string]time.Time),
		pendingHITL:    make(map[int64]string),
		pendingQuotas:  make(map[string]*PendingQuotaFallback),
		voiceChats:     make(map[string]bool),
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
	return sm.GetOrCreateTopicSession(chatID, 0)
}

// GetOrCreateTopicSession retrieves or creates the active session ID for a chat and optional forum topic thread.
func (sm *SessionManager) GetOrCreateTopicSession(chatID int64, threadID int) string {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now().UTC()
	sm.lastChatID = chatID
	sm.lastThreadID = threadID

	if threadID <= 0 {
		// 1. Check in-memory session and inactivity expiration
		if sessID, exists := sm.sessions[chatID]; exists && sessID != "" {
			lastActive, hasActive := sm.lastActivity[chatID]
			if hasActive && sm.sessionTimeout > 0 && now.Sub(lastActive) > sm.sessionTimeout {
				// Session expired due to inactivity -> start fresh session
				newSessID := sm.newSessionID(chatID)
				sm.bindChatSessionLocked(chatID, 0, newSessID, now)
				delete(sm.pendingHITL, chatID)
				return newSessID
			}
			sm.lastActivity[chatID] = now
			sm.sessionOwners[sessID] = chatTopicRef{chatID: chatID, threadID: 0}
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
						sm.bindChatSessionLocked(chatID, 0, latest.SessionID, now)
						return latest.SessionID
					}
				}
			}
		}

		// 3. Fallback: generate a fresh unique session ID
		newSessID := sm.newSessionID(chatID)
		sm.bindChatSessionLocked(chatID, 0, newSessID, now)
		delete(sm.pendingHITL, chatID)
		return newSessID
	}

	// Topic-scoped session (threadID > 0)
	key := chatTopicKey(chatID, threadID)
	if sessID, exists := sm.topicSessions[key]; exists && sessID != "" {
		lastActive, hasActive := sm.topicActivity[key]
		if hasActive && sm.sessionTimeout > 0 && now.Sub(lastActive) > sm.sessionTimeout {
			newSessID := sm.newTopicSessionID(chatID, threadID)
			sm.bindChatSessionLocked(chatID, threadID, newSessID, now)
			return newSessID
		}
		sm.topicActivity[key] = now
		sm.sessionOwners[sessID] = chatTopicRef{chatID: chatID, threadID: threadID}
		return sessID
	}

	newSessID := sm.newTopicSessionID(chatID, threadID)
	sm.bindChatSessionLocked(chatID, threadID, newSessID, now)
	return newSessID
}

// ResetSession generates and binds a fresh session ID for the given chat ID.
func (sm *SessionManager) ResetSession(chatID int64) string {
	return sm.ResetTopicSession(chatID, 0)
}

// ResetTopicSession generates and binds a fresh session ID for the given chat and topic thread.
func (sm *SessionManager) ResetTopicSession(chatID int64, threadID int) string {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now().UTC()
	var newSessID string
	if threadID > 0 {
		newSessID = sm.newTopicSessionID(chatID, threadID)
	} else {
		newSessID = sm.newSessionID(chatID)
		delete(sm.pendingHITL, chatID)
	}
	sm.bindChatSessionLocked(chatID, threadID, newSessID, now)
	return newSessID
}

// SetActiveSession binds an explicit session ID to the specified chat and topic thread.
func (sm *SessionManager) SetActiveSession(chatID int64, threadID int, sessionID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	now := time.Now().UTC()
	sm.lastChatID = chatID
	sm.lastThreadID = threadID
	sm.bindChatSessionLocked(chatID, threadID, sessionID, now)
	if threadID <= 0 {
		delete(sm.pendingHITL, chatID)
	}
}

func (sm *SessionManager) bindChatSessionLocked(chatID int64, threadID int, sessionID string, now time.Time) {
	if threadID > 0 {
		key := chatTopicKey(chatID, threadID)
		if old := sm.topicSessions[key]; old != "" && old != sessionID {
			delete(sm.sessionOwners, old)
		}
		sm.topicSessions[key] = sessionID
		sm.topicActivity[key] = now
	} else {
		if old := sm.sessions[chatID]; old != "" && old != sessionID {
			delete(sm.sessionOwners, old)
		}
		sm.sessions[chatID] = sessionID
		sm.lastActivity[chatID] = now
	}
	if sessionID != "" {
		sm.sessionOwners[sessionID] = chatTopicRef{chatID: chatID, threadID: threadID}
	}
}

func (sm *SessionManager) newSessionID(chatID int64) string {
	return fmt.Sprintf("tg_chat_%d_%s", chatID, uuid.NewString()[:8])
}

func (sm *SessionManager) newTopicSessionID(chatID int64, threadID int) string {
	return fmt.Sprintf("tg_chat_%d_t%d_%s", chatID, threadID, uuid.NewString()[:8])
}

// GetChatForSession returns the chat and topic thread owning the given session ID, if known.
func (sm *SessionManager) GetChatForSession(sessionID string) (int64, int, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	ref, ok := sm.sessionOwners[sessionID]
	return ref.chatID, ref.threadID, ok
}

// LastActiveChat returns the most recently active chat and topic thread, falling back to the first allowed user ID.
func (sm *SessionManager) LastActiveChat() (int64, int, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	if sm.lastChatID != 0 {
		return sm.lastChatID, sm.lastThreadID, true
	}
	if len(sm.allowedOrder) > 0 {
		return sm.allowedOrder[0], 0, true
	}
	return 0, 0, false
}

// SetPendingQuota stores a pending quota-fallback retry entry keyed by its short ID.
func (sm *SessionManager) SetPendingQuota(entry *PendingQuotaFallback) {
	if entry == nil || entry.ID == "" {
		return
	}
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.pendingQuotas[entry.ID] = entry
}

// GetPendingQuota retrieves a pending quota-fallback retry entry by ID.
func (sm *SessionManager) GetPendingQuota(id string) (*PendingQuotaFallback, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	entry, ok := sm.pendingQuotas[id]
	return entry, ok
}

// ClearPendingQuota removes a pending quota-fallback entry.
func (sm *SessionManager) ClearPendingQuota(id string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	delete(sm.pendingQuotas, id)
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

// SetVoiceEnabled configures automatic TTS voice-note replies for a Telegram chat/topic.
func (sm *SessionManager) SetVoiceEnabled(chatID int64, threadID int, enabled bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if sm.voiceChats == nil {
		sm.voiceChats = make(map[string]bool)
	}
	key := chatTopicKey(chatID, threadID)
	if enabled {
		sm.voiceChats[key] = true
	} else {
		delete(sm.voiceChats, key)
	}
}

// IsVoiceEnabled reports whether automatic TTS voice-note replies are enabled for a Telegram chat/topic.
func (sm *SessionManager) IsVoiceEnabled(chatID int64, threadID int) bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.voiceChats[chatTopicKey(chatID, threadID)]
}
