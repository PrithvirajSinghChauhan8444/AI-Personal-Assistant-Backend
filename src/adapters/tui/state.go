package tui

import (
	"strings"
	"sync"
	"time"
)

// ConversationRole identifies the author of a TUI conversation entry.
type ConversationRole string

const (
	RoleSystem    ConversationRole = "system"
	RoleUser      ConversationRole = "user"
	RoleAssistant ConversationRole = "assistant"
	RoleError     ConversationRole = "error"
)

// ConversationMessage stores a structured conversation turn for width-aware Markdown rendering.
type ConversationMessage struct {
	Role      ConversationRole
	Content   string
	Timestamp time.Time
}

// UIState is the central synchronized state for the TUI adapter.
type UIState struct {
	mu sync.Mutex

	// Dimensions
	Width  int
	Height int

	// View Controls
	ShowLogsPane bool

	// Conversation Viewport
	Messages          []ConversationMessage
	ConversationLines []string
	ActiveResponse    strings.Builder
	ResponseScroll    int
	IsGenerating      bool

	// Telemetry & Logs
	Logs       []LogEntry
	LogsScroll int

	// Input Bar & Editing
	InputBuffer  []rune
	CursorPos    int
	History      []string
	HistoryIndex int

	// Auto-Suggestion Popup
	Suggestions      []SuggestionItem
	SelectedSuggest  int
	IsSuggestVisible bool
	ActiveWordStart  int
	ActivePrefix     string

	// Status & Metadata
	SessionID     string
	ActiveAgent   string
	AssignedModel string
	StatusMessage string
	ErrorMessage  string
	LastActivity  time.Time
}

// NewUIState initializes default state values.
func NewUIState(sessionID string) *UIState {
	welcome := "Welcome to Assistant TUI. Type a prompt, '/' for commands, or '@' for agents."
	return &UIState{
		Width:        100,
		Height:       30,
		ShowLogsPane: true,
		Messages: []ConversationMessage{
			{Role: RoleSystem, Content: welcome, Timestamp: time.Now()},
		},
		ConversationLines: []string{welcome},
		History:           []string{},
		HistoryIndex:      -1,
		SessionID:         sessionID,
		ActiveAgent:       "manager",
		AssignedModel:     "gemini-2.5-flash",
		LastActivity:      time.Now(),
	}
}

// AppendMessage records a conversation message for width-aware Markdown rendering (thread-safe).
func (s *UIState) AppendMessage(role ConversationRole, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendMessageLocked(role, content)
}

func (s *UIState) appendMessageLocked(role ConversationRole, content string) {
	if strings.TrimSpace(content) == "" {
		return
	}
	s.Messages = append(s.Messages, ConversationMessage{
		Role:      role,
		Content:   content,
		Timestamp: time.Now(),
	})

	switch role {
	case RoleUser:
		s.ConversationLines = append(s.ConversationLines, "User: "+content)
	case RoleAssistant:
		lines := strings.Split(content, "\n")
		for i, line := range lines {
			if i == 0 {
				s.ConversationLines = append(s.ConversationLines, "Assistant: "+line)
			} else {
				s.ConversationLines = append(s.ConversationLines, "           "+line)
			}
		}
	case RoleError:
		s.ConversationLines = append(s.ConversationLines, "Error: "+content)
	default:
		s.ConversationLines = append(s.ConversationLines, strings.Split(content, "\n")...)
	}
	s.LastActivity = time.Now()
}

// ClearMessages clears conversation history and resets scroll (thread-safe).
func (s *UIState) ClearMessages() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Messages = nil
	s.ConversationLines = nil
	s.ResponseScroll = 0
}

// AppendLog adds an operational telemetry log entry (thread-safe).
func (s *UIState) AppendLog(category, message string, isError bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLogLocked(category, message, isError)
}

func (s *UIState) appendLogLocked(category, message string, isError bool) {
	entry := LogEntry{
		Timestamp: time.Now(),
		Category:  category,
		Message:   message,
		IsError:   isError,
	}
	s.Logs = append(s.Logs, entry)
	if len(s.Logs) > 300 {
		s.Logs = s.Logs[len(s.Logs)-300:]
	}
	s.LastActivity = time.Now()
}

// ResetInput clears the input prompt after submission.
func (s *UIState) ResetInput() {
	if len(s.InputBuffer) > 0 {
		text := string(s.InputBuffer)
		s.History = append(s.History, text)
	}
	s.InputBuffer = nil
	s.CursorPos = 0
	s.HistoryIndex = -1
	s.IsSuggestVisible = false
	s.Suggestions = nil
}
