package scheduler

import (
	"context"
	"errors"
	"time"

	"assistant/src/notify"
)

var (
	// ErrItemNotFound is returned when a scheduled item ID does not exist.
	ErrItemNotFound = errors.New("scheduled item not found")
	// ErrInvalidSchedule is returned when schedule timing or fields are invalid.
	ErrInvalidSchedule = errors.New("invalid schedule definition")
	// ErrInvalidPreset is returned when an unknown preset ID is requested.
	ErrInvalidPreset = errors.New("unknown scheduler preset")
)

// ItemKind classifies what a scheduled item executes when triggered.
type ItemKind string

const (
	KindAlarm         ItemKind = "alarm"
	KindSchedule      ItemKind = "schedule"
	KindSmartSchedule ItemKind = "smart_schedule"
	KindSmartRoutine  ItemKind = "smart_routine"
)

// ItemStatus tracks the lifecycle state of a scheduled item.
type ItemStatus string

const (
	StatusActive    ItemStatus = "active"
	StatusPaused    ItemStatus = "paused"
	StatusRinging   ItemStatus = "ringing"
	StatusSnoozed   ItemStatus = "snoozed"
	StatusCompleted ItemStatus = "completed"
	StatusDisabled  ItemStatus = "disabled"
)

// NotifyMode governs when a schedule or routine emits a desktop notification.
type NotifyMode string

const (
	NotifyAlways   NotifyMode = "always"
	NotifyOnChange NotifyMode = "on_change"
	NotifyOnError  NotifyMode = "on_error"
	NotifyNever    NotifyMode = "never"
)

// RunStatus records the outcome of a single execution attempt.
type RunStatus string

const (
	RunStatusSuccess  RunStatus = "success"
	RunStatusError    RunStatus = "error"
	RunStatusDeferred RunStatus = "deferred"
	RunStatusSkipped  RunStatus = "skipped"
)

// SmartCondition defines context-aware gating rules before firing a smart item.
type SmartCondition struct {
	QuietHoursStart     string `json:"quiet_hours_start,omitempty"`
	QuietHoursEnd       string `json:"quiet_hours_end,omitempty"`
	ActiveWindowStart   string `json:"active_window_start,omitempty"`
	ActiveWindowEnd     string `json:"active_window_end,omitempty"`
	AllowedWeekdays     []int  `json:"allowed_weekdays,omitempty"`
	DeferWhenFullscreen bool   `json:"defer_when_fullscreen,omitempty"`
	DeferWhenLocked     bool   `json:"defer_when_locked,omitempty"`
	CooldownMinutes     int    `json:"cooldown_minutes,omitempty"`
	MaxDeferMinutes     int    `json:"max_defer_minutes,omitempty"`
}

// RoutineStep represents one step inside a multi-step smart routine.
type RoutineStep struct {
	Type        string `json:"type"` // "toast", "alarm", "prompt"
	Title       string `json:"title,omitempty"`
	Message     string `json:"message,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	TargetAgent string `json:"target_agent,omitempty"`
	Speak       bool   `json:"speak,omitempty"`
	PlayChime   bool   `json:"play_chime,omitempty"`
}

// ScheduledItem persists an alarm, schedule, smart schedule, or smart routine.
type ScheduledItem struct {
	ID                  string          `json:"id"`
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	Kind                ItemKind        `json:"kind"`
	Status              ItemStatus      `json:"status"`
	ScheduleExpr        string          `json:"schedule_expr,omitempty"`
	RunAt               *time.Time      `json:"run_at,omitempty"`
	Timezone            string          `json:"timezone"`
	OneShot             bool            `json:"one_shot"`
	SnoozeMinutes       int             `json:"snooze_minutes"`
	SpeakText           string          `json:"speak_text,omitempty"`
	SoundEnabled        bool            `json:"sound_enabled"`
	SpeakEnabled        bool            `json:"speak_enabled"`
	Prompt              string          `json:"prompt,omitempty"`
	TargetAgent         string          `json:"target_agent,omitempty"`
	AllowedCapabilities []string        `json:"allowed_capabilities,omitempty"`
	NotifyMode          NotifyMode      `json:"notify_mode"`
	LastOutputHash      string          `json:"last_output_hash,omitempty"`
	Smart               *SmartCondition `json:"smart,omitempty"`
	Steps               []RoutineStep   `json:"steps,omitempty"`
	PresetID            string          `json:"preset_id,omitempty"`
	NextRunAt           *time.Time      `json:"next_run_at,omitempty"`
	LastRunAt           *time.Time      `json:"last_run_at,omitempty"`
	SnoozedUntil        *time.Time      `json:"snoozed_until,omitempty"`
	DeferredCount       int             `json:"deferred_count"`
	RunCount            int             `json:"run_count"`
	LastStatus          string          `json:"last_status,omitempty"`
	LastError           string          `json:"last_error,omitempty"`
	LastOutput          string          `json:"last_output,omitempty"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

// CreateItemInput supplies fields required to register a new scheduled item.
type CreateItemInput struct {
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	Kind                ItemKind        `json:"kind"`
	ScheduleExpr        string          `json:"schedule_expr,omitempty"`
	RunAt               *time.Time      `json:"run_at,omitempty"`
	Timezone            string          `json:"timezone,omitempty"`
	OneShot             *bool           `json:"one_shot,omitempty"`
	SnoozeMinutes       int             `json:"snooze_minutes,omitempty"`
	SpeakText           string          `json:"speak_text,omitempty"`
	SoundEnabled        *bool           `json:"sound_enabled,omitempty"`
	SpeakEnabled        *bool           `json:"speak_enabled,omitempty"`
	Prompt              string          `json:"prompt,omitempty"`
	TargetAgent         string          `json:"target_agent,omitempty"`
	AllowedCapabilities []string        `json:"allowed_capabilities,omitempty"`
	NotifyMode          NotifyMode      `json:"notify_mode,omitempty"`
	Smart               *SmartCondition `json:"smart,omitempty"`
	Steps               []RoutineStep   `json:"steps,omitempty"`
	PresetID            string          `json:"preset_id,omitempty"`
}

// UpdateItemInput specifies mutable fields when updating an existing item.
type UpdateItemInput struct {
	Name                *string         `json:"name,omitempty"`
	Description         *string         `json:"description,omitempty"`
	Status              *ItemStatus     `json:"status,omitempty"`
	ScheduleExpr        *string         `json:"schedule_expr,omitempty"`
	RunAt               *time.Time      `json:"run_at,omitempty"`
	Timezone            *string         `json:"timezone,omitempty"`
	SnoozeMinutes       *int            `json:"snooze_minutes,omitempty"`
	SpeakText           *string         `json:"speak_text,omitempty"`
	SoundEnabled        *bool           `json:"sound_enabled,omitempty"`
	SpeakEnabled        *bool           `json:"speak_enabled,omitempty"`
	Prompt              *string         `json:"prompt,omitempty"`
	TargetAgent         *string         `json:"target_agent,omitempty"`
	AllowedCapabilities []string        `json:"allowed_capabilities,omitempty"`
	NotifyMode          *NotifyMode     `json:"notify_mode,omitempty"`
	Smart               *SmartCondition `json:"smart,omitempty"`
	Steps               []RoutineStep   `json:"steps,omitempty"`
}

// ItemFilter filters queries for scheduled items.
type ItemFilter struct {
	Kind   ItemKind
	Status ItemStatus
}

// RunRecord stores a historical execution attempt for diagnostics and auditing.
type RunRecord struct {
	ID             int64     `json:"id"`
	ItemID         string    `json:"item_id"`
	ItemName       string    `json:"item_name"`
	Kind           ItemKind  `json:"kind"`
	SessionID      string    `json:"session_id,omitempty"`
	Status         RunStatus `json:"status"`
	Notified       bool      `json:"notified"`
	OutputSummary  string    `json:"output_summary,omitempty"`
	ErrorMessage   string    `json:"error_message,omitempty"`
	DeferReason    string    `json:"defer_reason,omitempty"`
	DurationMs     int64     `json:"duration_ms"`
	ExecutedAt     time.Time `json:"executed_at"`
}

// SchedulerStats summarizes live daemon metrics and item counts.
type SchedulerStats struct {
	Running        bool            `json:"running"`
	TotalItems     int             `json:"total_items"`
	ActiveItems    int             `json:"active_items"`
	RingingAlarms  int             `json:"ringing_alarms"`
	SnoozedAlarms  int             `json:"snoozed_alarms"`
	TotalRuns      int             `json:"total_runs"`
	ByKind         map[string]int  `json:"by_kind"`
	LastTickAt     *time.Time      `json:"last_tick_at,omitempty"`
}

// TurnDispatchRequest encapsulates an isolated autonomous turn requested by the scheduler.
type TurnDispatchRequest struct {
	SessionID           string   `json:"session_id"`
	ItemID              string   `json:"item_id"`
	ItemName            string   `json:"item_name"`
	TargetAgent         string   `json:"target_agent"`
	Prompt              string   `json:"prompt"`
	AllowedCapabilities []string `json:"allowed_capabilities,omitempty"`
}

// TurnDispatchResult returns the synthesized output of an autonomous turn.
type TurnDispatchResult struct {
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id,omitempty"`
	Output    string `json:"output"`
}

// SchedulerEvent emits lifecycle telemetry to interested observers.
type SchedulerEvent struct {
	Type      string    `json:"type"`
	ItemID    string    `json:"item_id"`
	ItemName  string    `json:"item_name"`
	Kind      ItemKind  `json:"kind"`
	Status    string    `json:"status"`
	Message   string    `json:"message,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// DesktopState captures user presence/window state for smart schedule deferral.
type DesktopState struct {
	Fullscreen   bool   `json:"fullscreen"`
	ScreenLocked bool   `json:"screen_locked"`
	ActiveClass  string `json:"active_class,omitempty"`
}

// AlertNotifier dispatches desktop toasts and alarm alerts.
type AlertNotifier interface {
	SendToast(ctx context.Context, req notify.ToastRequest) (notify.ToastResult, error)
	TriggerAlarm(ctx context.Context, req notify.AlarmAlertRequest) (notify.AlarmAlertResult, error)
}

// TurnDispatcher runs isolated autonomous agent turns on behalf of the scheduler.
type TurnDispatcher interface {
	DispatchTurn(ctx context.Context, req TurnDispatchRequest) (TurnDispatchResult, error)
}

// EventPublisher broadcasts scheduler lifecycle events.
type EventPublisher interface {
	PublishSchedulerEvent(ctx context.Context, ev SchedulerEvent)
}

// DesktopContextProbe inspects desktop fullscreen and lock state.
type DesktopContextProbe interface {
	InspectDesktopState(ctx context.Context) DesktopState
}
