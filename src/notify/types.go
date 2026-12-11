package notify

import (
	"context"
	"time"
)

// Urgency defines the visual priority of an OS desktop toast notification.
type Urgency string

const (
	UrgencyLow      Urgency = "low"
	UrgencyNormal   Urgency = "normal"
	UrgencyCritical Urgency = "critical"
)

// ChimeKind identifies the synthesized or system audio alert profile.
type ChimeKind string

const (
	ChimeToast ChimeKind = "toast"
	ChimeAlarm ChimeKind = "alarm"
)

// ToastRequest describes an OS desktop toast notification.
type ToastRequest struct {
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	Urgency    Urgency   `json:"urgency,omitempty"`
	DurationMs int       `json:"duration_ms,omitempty"`
	AppName    string    `json:"app_name,omitempty"`
	Icon       string    `json:"icon,omitempty"`
	PlayChime  bool      `json:"play_chime,omitempty"`
	ChimeKind  ChimeKind `json:"chime_kind,omitempty"`
}

// ToastResult reports the outcome of a desktop toast dispatch.
type ToastResult struct {
	Delivered    bool      `json:"delivered"`
	Backend      string    `json:"backend"`
	ChimePlayed  bool      `json:"chime_played"`
	Warning      string    `json:"warning,omitempty"`
	DispatchedAt time.Time `json:"dispatched_at"`
}

// AlarmAlertRequest describes an audible and visual alarm alert.
type AlarmAlertRequest struct {
	AlarmID      string `json:"alarm_id,omitempty"`
	Label        string `json:"label"`
	Message      string `json:"message"`
	SpeakText    string `json:"speak_text,omitempty"`
	SoundEnabled bool   `json:"sound_enabled"`
	SpeakEnabled bool   `json:"speak_enabled"`
	RepeatChimes int    `json:"repeat_chimes,omitempty"`
}

// AlarmAlertResult summarizes the multi-channel alarm alert outcome.
type AlarmAlertResult struct {
	Toast       ToastResult `json:"toast"`
	ChimePlayed bool        `json:"chime_played"`
	Spoken      bool        `json:"spoken"`
	Warnings    []string    `json:"warnings,omitempty"`
}

// SpeakFunc synthesizes and plays spoken text for alarm alerts.
type SpeakFunc func(ctx context.Context, text string) error

// SoundPlayer plays a notification or alarm chime.
type SoundPlayer interface {
	PlayChime(ctx context.Context, kind ChimeKind) error
}

// CommandRunner abstracts subprocess execution for cross-platform dispatch and testing.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// Notifier dispatches desktop toast notifications and multi-channel alarm alerts.
type Notifier interface {
	SendToast(ctx context.Context, req ToastRequest) (ToastResult, error)
	TriggerAlarm(ctx context.Context, req AlarmAlertRequest) (AlarmAlertResult, error)
}
