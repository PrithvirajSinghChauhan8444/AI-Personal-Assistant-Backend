package telegram

import (
	"context"
	"time"

	"assistant/src/adapters/cli"
	"assistant/src/gateway"
	"assistant/src/orchestrator/session"
)

// ParseMode defines the text formatting mode for Telegram messages.
type ParseMode string

const (
	ParseModeMarkdown ParseMode = "Markdown"
	ParseModeHTML     ParseMode = "HTML"
)

// ChatAction defines chat status indicators such as typing.
type ChatAction string

const (
	ActionTyping ChatAction = "typing"
)

// User represents a Telegram user.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
}

// Chat represents a Telegram chat (private, group, or channel).
type Chat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title,omitempty"`
}

// Message represents a Telegram message.
type Message struct {
	MessageID       int      `json:"message_id"`
	MessageThreadID int      `json:"message_thread_id,omitempty"`
	From            *User    `json:"from,omitempty"`
	Chat            *Chat    `json:"chat"`
	ReplyToMessage  *Message `json:"reply_to_message,omitempty"`
	Text            string   `json:"text,omitempty"`
	Date            int64    `json:"date"`
}

// DaemonStatus represents the operational status of a background daemon service.
type DaemonStatus = cli.DaemonStatus

// DaemonProvider exposes lifecycle operations and health inspection for background daemons.
type DaemonProvider = cli.DaemonProvider

// PendingQuotaFallback stores context for an interactive HTTP 429 model fallback prompt.
type PendingQuotaFallback struct {
	ID          string
	ChatID      int64
	ThreadID    int
	SessionID   string
	TargetAgent string
	Prompt      string
	Models      []string
	CreatedAt   time.Time
}

type threadIDContextKey struct{}

// WithMessageThreadID attaches a Telegram forum topic thread ID to ctx for outbound API calls.
func WithMessageThreadID(ctx context.Context, threadID int) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if threadID <= 0 {
		return ctx
	}
	return context.WithValue(ctx, threadIDContextKey{}, threadID)
}

// MessageThreadIDFromContext retrieves an attached Telegram forum topic thread ID from ctx.
func MessageThreadIDFromContext(ctx context.Context) int {
	if ctx == nil {
		return 0
	}
	if v, ok := ctx.Value(threadIDContextKey{}).(int); ok && v > 0 {
		return v
	}
	return 0
}

// InlineKeyboardButton represents one button in an inline keyboard.
type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	URL          string `json:"url,omitempty"`
}

// InlineKeyboardMarkup represents an inline keyboard markup attached to a message.
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

// CallbackQuery represents an incoming callback query from an inline keyboard button.
type CallbackQuery struct {
	ID      string   `json:"id"`
	From    *User    `json:"from"`
	Message *Message `json:"message,omitempty"`
	Data    string   `json:"data"`
}

// Update represents an incoming update from the Telegram Bot API.
type Update struct {
	UpdateID      int            `json:"update_id"`
	Message       *Message       `json:"message,omitempty"`
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
}

// BotCommand represents a bot command registered with Telegram's setMyCommands.
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// RestartRequest describes an inbound restart request initiated from Telegram.
type RestartRequest struct {
	ChatID    int64
	MessageID int
	UserID    int64
	Args      []string
	Rebuild   bool
}

// RestartState records pending restart metadata persisted across process restarts.
type RestartState struct {
	ChatID      int64     `json:"chat_id"`
	MessageID   int       `json:"message_id"`
	UserID      int64     `json:"user_id"`
	RequestedAt time.Time `json:"requested_at"`
	Rebuild     bool      `json:"rebuild"`
}

// Restarter defines the interface for restarting the assistant server and checking startup status.
type Restarter interface {
	Restart(ctx context.Context, req RestartRequest, client BotClient) error
	CheckPendingRestart(ctx context.Context, client BotClient) error
}

// Config holds operational settings for the Telegram adapter and bot service.
type Config struct {
	// BotClient abstracts Telegram API communication (HTTP or Mock).
	Client BotClient

	// Gateway provides the connection to Layer 1 turn execution and HITL controls.
	Gateway *gateway.Gateway

	// Token is the Telegram Bot API token.
	Token string

	// APIURL overrides the default Telegram Bot API endpoint (e.g. for local Bot API servers).
	APIURL string

	// ChatID is the default or bound chat ID (used for standalone observers).
	ChatID int64

	// AllowedUserIDs defines the whitelist of authorized Telegram user IDs.
	AllowedUserIDs []int64

	// ThrottleInterval controls minimum delay between message edits to avoid rate limits.
	ThrottleInterval time.Duration

	// PollingTimeout controls long-polling HTTP timeout in seconds (default: 30s).
	PollingTimeout time.Duration

	// MaxMessageLength sets maximum character limit per message chunk (default: 3500).
	MaxMessageLength int

	// Restarter provides the mechanism for restarting the assistant process remotely.
	Restarter Restarter

	// ConfigDir points to the config directory containing credentials and tokens (default: "config").
	ConfigDir string

	// Store provides SQLite session persistence to resume active sessions across restarts.
	Store session.Store

	// SessionTimeout defines the inactivity duration after which a fresh session is started (default: 2 hours).
	SessionTimeout time.Duration

	// DaemonProvider exposes background daemon status and lifecycle controls.
	DaemonProvider DaemonProvider
}

// DefaultThrottleInterval is the default rate limit delay between progress edits.
const DefaultThrottleInterval = 1 * time.Second

// DefaultPollingTimeout is the default long-polling timeout.
const DefaultPollingTimeout = 30 * time.Second

// DefaultMaxMessageLength is the safe character threshold under Telegram's 4096 rune limit.
const DefaultMaxMessageLength = 3500

// DefaultSessionTimeout is the default inactivity timeout after which a new Telegram session is started.
const DefaultSessionTimeout = 2 * time.Hour

// VoiceSender is an optional BotClient extension for uploading native Telegram voice notes (sendVoice).
type VoiceSender interface {
	SendVoiceWithConfirmation(ctx context.Context, chatID int64, filePath string, caption string) (*SentDocumentResult, error)
}

// AudioSender is an optional BotClient extension for uploading audio tracks (sendAudio).
type AudioSender interface {
	SendAudioWithConfirmation(ctx context.Context, chatID int64, filePath string, caption string) (*SentDocumentResult, error)
}
