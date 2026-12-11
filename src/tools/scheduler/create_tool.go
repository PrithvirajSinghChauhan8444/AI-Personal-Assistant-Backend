package schedulertools

import (
	"context"
	"fmt"

	"assistant/src/scheduler"
	"assistant/src/tools"
)

// ScheduleCreateTool creates alarms, schedules, smart schedules, or smart routines.
type ScheduleCreateTool struct {
	svc ScheduleService
}

// NewScheduleCreateTool constructs a schedule_create tool bound to svc.
func NewScheduleCreateTool(svc ScheduleService) *ScheduleCreateTool {
	return &ScheduleCreateTool{svc: svc}
}

func (t *ScheduleCreateTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "schedule_create",
		Category:    "scheduler",
		Description: "Creates a persistent alarm, one-shot/recurring schedule, smart schedule, or multi-step smart routine (or activates a built-in preset).",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"name": {"type": "string", "description": "Human-readable name (optional if preset_id is provided)"},
				"description": {"type": "string", "description": "Details or reminder message"},
				"kind": {"type": "string", "enum": ["alarm", "schedule", "smart_schedule", "smart_routine"], "default": "schedule"},
				"preset_id": {"type": "string", "description": "Optional built-in preset ID (e.g. morning_briefing, assignment_radar, inbox_digest, evening_summary, break_coach)"},
				"schedule_expr": {"type": "string", "description": "5-field cron (e.g. '0 8 * * 1-5'), @hourly, @daily, @weekdays, @weekends, or @every 30m"},
				"run_at": {"type": "string", "description": "One-shot trigger time in RFC3339, 'YYYY-MM-DD HH:MM', 'HH:MM', or relative '+30s' / '+15m'"},
				"in_seconds": {"type": "integer", "description": "Convenience offset in seconds from now for short one-shot alarms/reminders"},
				"in_minutes": {"type": "integer", "description": "Convenience offset in minutes from now for one-shot alarms/reminders"},
				"timezone": {"type": "string", "description": "IANA timezone (e.g. 'Asia/Kolkata', 'UTC')"},
				"one_shot": {"type": "boolean", "description": "Whether the item runs once and completes"},
				"snooze_minutes": {"type": "integer", "description": "Default snooze duration in minutes for alarms (default: 5)"},
				"speak_text": {"type": "string", "description": "Optional text to speak aloud when alarm rings"},
				"sound_enabled": {"type": "boolean", "description": "Play chime on notification/alarm (default: true)"},
				"speak_enabled": {"type": "boolean", "description": "Speak alert aloud via local TTS (default: false)"},
				"prompt": {"type": "string", "description": "Autonomous agent prompt to run when triggered"},
				"target_agent": {"type": "string", "description": "Optional target worker (e.g. 'productivity', 'system', 'research', or 'auto')"},
				"notify_mode": {"type": "string", "enum": ["always", "on_change", "on_error", "never"], "default": "always"},
				"smart": {
					"type": "object",
					"description": "Smart deferral conditions",
					"properties": {
						"quiet_hours_start": {"type": "string"},
						"quiet_hours_end": {"type": "string"},
						"active_window_start": {"type": "string"},
						"active_window_end": {"type": "string"},
						"allowed_weekdays": {"type": "array", "items": {"type": "integer"}},
						"defer_when_fullscreen": {"type": "boolean"},
						"defer_when_locked": {"type": "boolean"},
						"cooldown_minutes": {"type": "integer"},
						"max_defer_minutes": {"type": "integer"}
					}
				},
				"steps": {
					"type": "array",
					"description": "Routine steps for smart_routine",
					"items": {
						"type": "object",
						"properties": {
							"type": {"type": "string", "enum": ["prompt", "toast", "alarm"]},
							"title": {"type": "string"},
							"message": {"type": "string"},
							"prompt": {"type": "string"},
							"target_agent": {"type": "string"},
							"speak": {"type": "boolean"},
							"play_chime": {"type": "boolean"}
						},
						"required": ["type"]
					}
				}
			}
		}`,
		PromptUsageTip:     "Use schedule_create to set alarms, reminders, recurring cron tasks, smart schedules, or built-in smart routines. Call sys_get_time first when resolving relative dates.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "scheduler",
	}
}

func (t *ScheduleCreateTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}

	var args struct {
		Name          string                    `json:"name"`
		Description   string                    `json:"description"`
		Kind          scheduler.ItemKind        `json:"kind"`
		PresetID      string                    `json:"preset_id"`
		ScheduleExpr  string                    `json:"schedule_expr"`
		RunAt         string                    `json:"run_at"`
		InSeconds     int                       `json:"in_seconds"`
		InMinutes     int                       `json:"in_minutes"`
		Timezone      string                    `json:"timezone"`
		OneShot       *bool                     `json:"one_shot"`
		SnoozeMinutes int                       `json:"snooze_minutes"`
		SpeakText     string                    `json:"speak_text"`
		SoundEnabled  *bool                     `json:"sound_enabled"`
		SpeakEnabled  *bool                     `json:"speak_enabled"`
		Prompt        string                    `json:"prompt"`
		TargetAgent   string                    `json:"target_agent"`
		NotifyMode    scheduler.NotifyMode      `json:"notify_mode"`
		Smart         *scheduler.SmartCondition `json:"smart"`
		Steps         []scheduler.RoutineStep   `json:"steps"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}

	runAt, err := parseRunAtValue(args.RunAt, args.InSeconds, args.InMinutes, args.Timezone)
	if err != nil {
		return toolError(err.Error()), nil
	}

	created, err := t.svc.Create(ctx, scheduler.CreateItemInput{
		Name:          args.Name,
		Description:   args.Description,
		Kind:          args.Kind,
		PresetID:      args.PresetID,
		ScheduleExpr:  args.ScheduleExpr,
		RunAt:         runAt,
		Timezone:      args.Timezone,
		OneShot:       args.OneShot,
		SnoozeMinutes: args.SnoozeMinutes,
		SpeakText:     args.SpeakText,
		SoundEnabled:  args.SoundEnabled,
		SpeakEnabled:  args.SpeakEnabled,
		Prompt:        args.Prompt,
		TargetAgent:   args.TargetAgent,
		NotifyMode:    args.NotifyMode,
		Smart:         args.Smart,
		Steps:         args.Steps,
	})
	if err != nil {
		return toolError(fmt.Sprintf("schedule_create failed: %v", err)), nil
	}
	return toolJSON(created)
}
