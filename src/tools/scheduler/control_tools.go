package schedulertools

import (
	"context"
	"fmt"
	"strings"

	"assistant/src/scheduler"
	"assistant/src/tools"
)

// ScheduleUpdateTool updates an existing alarm, schedule, or routine.
type ScheduleUpdateTool struct {
	svc ScheduleService
}

// NewScheduleUpdateTool constructs a schedule_update tool bound to svc.
func NewScheduleUpdateTool(svc ScheduleService) *ScheduleUpdateTool {
	return &ScheduleUpdateTool{svc: svc}
}

func (t *ScheduleUpdateTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "schedule_update",
		Category:    "scheduler",
		Description: "Updates an existing alarm, schedule, smart schedule, or routine (pause/resume, reschedule, edit prompt or smart conditions).",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"id": {"type": "string", "description": "Scheduled item ID"},
				"name": {"type": "string"},
				"description": {"type": "string"},
				"status": {"type": "string", "enum": ["active", "paused", "disabled"]},
				"schedule_expr": {"type": "string"},
				"run_at": {"type": "string"},
				"timezone": {"type": "string"},
				"snooze_minutes": {"type": "integer"},
				"speak_text": {"type": "string"},
				"sound_enabled": {"type": "boolean"},
				"speak_enabled": {"type": "boolean"},
				"prompt": {"type": "string"},
				"target_agent": {"type": "string"},
				"notify_mode": {"type": "string", "enum": ["always", "on_change", "on_error", "never"]},
				"smart": {"type": "object"}
			},
			"required": ["id"]
		}`,
		PromptUsageTip:     "Use schedule_update to pause, resume, reschedule, or modify an existing scheduled item by ID.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "scheduler",
	}
}

func (t *ScheduleUpdateTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}

	var args struct {
		ID            string                    `json:"id"`
		Name          *string                   `json:"name"`
		Description   *string                   `json:"description"`
		Status        *scheduler.ItemStatus     `json:"status"`
		ScheduleExpr  *string                   `json:"schedule_expr"`
		RunAt         string                    `json:"run_at"`
		Timezone      *string                   `json:"timezone"`
		SnoozeMinutes *int                      `json:"snooze_minutes"`
		SpeakText     *string                   `json:"speak_text"`
		SoundEnabled  *bool                     `json:"sound_enabled"`
		SpeakEnabled  *bool                     `json:"speak_enabled"`
		Prompt        *string                   `json:"prompt"`
		TargetAgent   *string                   `json:"target_agent"`
		NotifyMode    *scheduler.NotifyMode     `json:"notify_mode"`
		Smart         *scheduler.SmartCondition `json:"smart"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}
	if strings.TrimSpace(args.ID) == "" {
		return toolError("id is required"), nil
	}

	tzHint := ""
	if args.Timezone != nil {
		tzHint = *args.Timezone
	}
	runAt, err := parseRunAtValue(args.RunAt, 0, 0, tzHint)
	if err != nil {
		return toolError(err.Error()), nil
	}

	updated, err := t.svc.Update(ctx, args.ID, scheduler.UpdateItemInput{
		Name:          args.Name,
		Description:   args.Description,
		Status:        args.Status,
		ScheduleExpr:  args.ScheduleExpr,
		RunAt:         runAt,
		Timezone:      args.Timezone,
		SnoozeMinutes: args.SnoozeMinutes,
		SpeakText:     args.SpeakText,
		SoundEnabled:  args.SoundEnabled,
		SpeakEnabled:  args.SpeakEnabled,
		Prompt:        args.Prompt,
		TargetAgent:   args.TargetAgent,
		NotifyMode:    args.NotifyMode,
		Smart:         args.Smart,
	})
	if err != nil {
		return toolError(fmt.Sprintf("schedule_update failed: %v", err)), nil
	}
	return toolJSON(updated)
}

// ScheduleDeleteTool deletes a scheduled item by ID.
type ScheduleDeleteTool struct {
	svc ScheduleService
}

// NewScheduleDeleteTool constructs a schedule_delete tool bound to svc.
func NewScheduleDeleteTool(svc ScheduleService) *ScheduleDeleteTool {
	return &ScheduleDeleteTool{svc: svc}
}

func (t *ScheduleDeleteTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "schedule_delete",
		Category:    "scheduler",
		Description: "Deletes a scheduled alarm, schedule, or routine by ID.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"id": {"type": "string", "description": "Scheduled item ID to delete"}
			},
			"required": ["id"]
		}`,
		PromptUsageTip:     "Use schedule_delete to permanently remove an alarm or schedule.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "scheduler",
	}
}

func (t *ScheduleDeleteTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}
	var args struct {
		ID string `json:"id"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}
	if strings.TrimSpace(args.ID) == "" {
		return toolError("id is required"), nil
	}
	if err := t.svc.Delete(ctx, args.ID); err != nil {
		return toolError(fmt.Sprintf("schedule_delete failed: %v", err)), nil
	}
	return toolJSON(map[string]interface{}{
		"status": "deleted",
		"id":     args.ID,
	})
}

// ScheduleTriggerNowTool triggers a scheduled item immediately.
type ScheduleTriggerNowTool struct {
	svc ScheduleService
}

// NewScheduleTriggerNowTool constructs a schedule_trigger_now tool bound to svc.
func NewScheduleTriggerNowTool(svc ScheduleService) *ScheduleTriggerNowTool {
	return &ScheduleTriggerNowTool{svc: svc}
}

func (t *ScheduleTriggerNowTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "schedule_trigger_now",
		Category:    "scheduler",
		Description: "Executes an alarm, schedule, or smart routine immediately without waiting for its next scheduled run.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"id": {"type": "string", "description": "Scheduled item ID to run immediately"}
			},
			"required": ["id"]
		}`,
		PromptUsageTip:     "Use schedule_trigger_now to test or manually run a schedule or routine on demand.",
		Risk:               tools.RiskMedium,
		RequiredCapability: "scheduler",
	}
}

func (t *ScheduleTriggerNowTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}
	var args struct {
		ID string `json:"id"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}
	if strings.TrimSpace(args.ID) == "" {
		return toolError("id is required"), nil
	}
	rec, err := t.svc.TriggerNow(ctx, args.ID)
	if err != nil {
		return toolError(fmt.Sprintf("schedule_trigger_now failed: %v", err)), nil
	}
	return toolJSON(rec)
}

// ScheduleSnoozeTool snoozes a ringing or active alarm.
type ScheduleSnoozeTool struct {
	svc ScheduleService
}

// NewScheduleSnoozeTool constructs a schedule_snooze tool bound to svc.
func NewScheduleSnoozeTool(svc ScheduleService) *ScheduleSnoozeTool {
	return &ScheduleSnoozeTool{svc: svc}
}

func (t *ScheduleSnoozeTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "schedule_snooze",
		Category:    "scheduler",
		Description: "Snoozes a ringing or active alarm for a given number of minutes.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"id": {"type": "string", "description": "Alarm ID to snooze"},
				"minutes": {"type": "integer", "description": "Snooze duration in minutes (default: alarm's snooze_minutes or 5)"}
			},
			"required": ["id"]
		}`,
		PromptUsageTip:     "Use schedule_snooze when the user asks to snooze a ringing alarm.",
		Risk:               tools.RiskLow,
		RequiredCapability: "scheduler",
	}
}

func (t *ScheduleSnoozeTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}
	var args struct {
		ID      string `json:"id"`
		Minutes int    `json:"minutes"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}
	if strings.TrimSpace(args.ID) == "" {
		return toolError("id is required"), nil
	}
	item, err := t.svc.Snooze(ctx, args.ID, args.Minutes)
	if err != nil {
		return toolError(fmt.Sprintf("schedule_snooze failed: %v", err)), nil
	}
	return toolJSON(item)
}

// ScheduleDismissTool dismisses a ringing or snoozed alarm.
type ScheduleDismissTool struct {
	svc ScheduleService
}

// NewScheduleDismissTool constructs a schedule_dismiss tool bound to svc.
func NewScheduleDismissTool(svc ScheduleService) *ScheduleDismissTool {
	return &ScheduleDismissTool{svc: svc}
}

func (t *ScheduleDismissTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "schedule_dismiss",
		Category:    "scheduler",
		Description: "Dismisses a ringing or snoozed alarm (marks one-shot alarms completed or advances recurring alarms).",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"id": {"type": "string", "description": "Alarm ID to dismiss"}
			},
			"required": ["id"]
		}`,
		PromptUsageTip:     "Use schedule_dismiss when the user asks to stop or dismiss a ringing alarm.",
		Risk:               tools.RiskLow,
		RequiredCapability: "scheduler",
	}
}

func (t *ScheduleDismissTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}
	var args struct {
		ID string `json:"id"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}
	if strings.TrimSpace(args.ID) == "" {
		return toolError("id is required"), nil
	}
	item, err := t.svc.Dismiss(ctx, args.ID)
	if err != nil {
		return toolError(fmt.Sprintf("schedule_dismiss failed: %v", err)), nil
	}
	return toolJSON(item)
}
