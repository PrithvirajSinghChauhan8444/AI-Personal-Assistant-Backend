package scheduler

import (
	"fmt"
	"strings"
)

// RoutinePreset describes a reusable built-in smart routine or schedule template.
type RoutinePreset struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Kind        ItemKind        `json:"kind"`
	Schedule    string          `json:"schedule_expr"`
	NotifyMode  NotifyMode      `json:"notify_mode"`
	TargetAgent string          `json:"target_agent,omitempty"`
	Smart       *SmartCondition `json:"smart,omitempty"`
	Steps       []RoutineStep   `json:"steps,omitempty"`
}

// BuiltinPresets returns the built-in smart routine and wellness presets.
func BuiltinPresets() []RoutinePreset {
	return []RoutinePreset{
		{
			ID:          "morning_briefing",
			Name:        "Morning Briefing",
			Description: "Daily morning digest covering today's Google Calendar events, unread priority emails, and due coursework.",
			Kind:        KindSmartRoutine,
			Schedule:    "0 8 * * *",
			NotifyMode:  NotifyAlways,
			TargetAgent: "productivity",
			Smart: &SmartCondition{
				QuietHoursStart: "23:00",
				QuietHoursEnd:   "06:30",
				DeferWhenLocked: true,
			},
			Steps: []RoutineStep{
				{
					Type:        "prompt",
					Title:       "Morning Briefing",
					Prompt:      "Generate a concise morning briefing: check today's calendar events, highlight unread important emails, and list any assignments or tasks due in the next 48 hours.",
					TargetAgent: "productivity",
				},
				{
					Type:      "toast",
					Title:     "Morning Briefing Ready",
					PlayChime: true,
				},
			},
		},
		{
			ID:          "assignment_radar",
			Name:        "Assignment Radar",
			Description: "Periodic scan for new or soon-due Google Classroom assignments; notifies only when changes occur.",
			Kind:        KindSmartRoutine,
			Schedule:    "@every 2h",
			NotifyMode:  NotifyOnChange,
			TargetAgent: "productivity",
			Smart: &SmartCondition{
				QuietHoursStart:     "23:00",
				QuietHoursEnd:       "07:00",
				DeferWhenFullscreen: true,
			},
			Steps: []RoutineStep{
				{
					Type:        "prompt",
					Title:       "Assignment Radar",
					Prompt:      "Check Google Classroom posts and assignments across active courses and summarize anything new or due within the next 48 hours. If nothing is urgent, respond briefly.",
					TargetAgent: "productivity",
				},
				{
					Type:      "toast",
					Title:     "Classroom Update",
					PlayChime: true,
				},
			},
		},
		{
			ID:          "inbox_digest",
			Name:        "Smart Inbox Digest",
			Description: "Hourly inbox triage that notifies only when new unread important mail is detected.",
			Kind:        KindSmartRoutine,
			Schedule:    "@every 1h",
			NotifyMode:  NotifyOnChange,
			TargetAgent: "productivity",
			Smart: &SmartCondition{
				QuietHoursStart:     "22:30",
				QuietHoursEnd:       "07:30",
				DeferWhenFullscreen: true,
				DeferWhenLocked:     true,
			},
			Steps: []RoutineStep{
				{
					Type:        "prompt",
					Title:       "Smart Inbox Digest",
					Prompt:      "Check unread emails with gmail_check_unread and summarize only actionable or important messages in 3 concise bullet points.",
					TargetAgent: "productivity",
				},
				{
					Type:      "toast",
					Title:     "Inbox Digest",
					PlayChime: true,
				},
			},
		},
		{
			ID:          "evening_summary",
			Name:        "Evening Wrap-Up",
			Description: "Evening review of remaining tasks and tomorrow's early schedule.",
			Kind:        KindSmartRoutine,
			Schedule:    "0 21 * * *",
			NotifyMode:  NotifyAlways,
			TargetAgent: "productivity",
			Smart: &SmartCondition{
				DeferWhenLocked: true,
			},
			Steps: []RoutineStep{
				{
					Type:        "prompt",
					Title:       "Evening Wrap-Up",
					Prompt:      "Review pending Google Tasks and tomorrow's Google Calendar schedule, then prepare a short evening wrap-up.",
					TargetAgent: "productivity",
				},
				{
					Type:      "toast",
					Title:     "Evening Wrap-Up",
					PlayChime: true,
				},
			},
		},
		{
			ID:          "break_coach",
			Name:        "Break Coach",
			Description: "Ergonomic posture, hydration, and eye-rest reminder that defers while locked or fullscreen.",
			Kind:        KindSmartSchedule,
			Schedule:    "@every 50m",
			NotifyMode:  NotifyAlways,
			Smart: &SmartCondition{
				ActiveWindowStart:   "09:00",
				ActiveWindowEnd:     "23:00",
				DeferWhenFullscreen: true,
				DeferWhenLocked:     true,
			},
			Steps: []RoutineStep{
				{
					Type:      "toast",
					Title:     "Time for a Quick Break",
					Message:   "Look away from the screen for 20 seconds, stretch, and drink some water.",
					PlayChime: true,
				},
			},
		},
	}
}

// FindPreset locates a built-in preset by ID (case-insensitive).
func FindPreset(presetID string) (RoutinePreset, bool) {
	target := strings.ToLower(strings.TrimSpace(presetID))
	for _, p := range BuiltinPresets() {
		if p.ID == target {
			return p, true
		}
	}
	return RoutinePreset{}, false
}

// BuildItemFromPreset constructs a CreateItemInput populated from a preset plus caller overrides.
func BuildItemFromPreset(presetID, defaultTZ string, overrides CreateItemInput) (CreateItemInput, error) {
	preset, ok := FindPreset(presetID)
	if !ok {
		return CreateItemInput{}, fmt.Errorf("%w: %q", ErrInvalidPreset, presetID)
	}

	input := overrides
	input.PresetID = preset.ID
	if strings.TrimSpace(input.Name) == "" {
		input.Name = preset.Name
	}
	if strings.TrimSpace(input.Description) == "" {
		input.Description = preset.Description
	}
	if input.Kind == "" {
		input.Kind = preset.Kind
	}
	if strings.TrimSpace(input.ScheduleExpr) == "" && input.RunAt == nil {
		input.ScheduleExpr = preset.Schedule
	}
	if strings.TrimSpace(input.Timezone) == "" {
		input.Timezone = defaultTZ
	}
	if input.NotifyMode == "" {
		input.NotifyMode = preset.NotifyMode
	}
	if strings.TrimSpace(input.TargetAgent) == "" {
		input.TargetAgent = preset.TargetAgent
	}
	if input.Smart == nil && preset.Smart != nil {
		smartCopy := *preset.Smart
		input.Smart = &smartCopy
	}
	if len(input.Steps) == 0 && len(preset.Steps) > 0 {
		input.Steps = append([]RoutineStep(nil), preset.Steps...)
	}
	return input, nil
}
