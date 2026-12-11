package schedulertools

import (
	"context"
	"fmt"
	"strings"

	"assistant/src/scheduler"
	"assistant/src/tools"
)

// ScheduleListTool lists alarms, schedules, smart schedules, and smart routines.
type ScheduleListTool struct {
	svc ScheduleService
}

// NewScheduleListTool constructs a schedule_list tool bound to svc.
func NewScheduleListTool(svc ScheduleService) *ScheduleListTool {
	return &ScheduleListTool{svc: svc}
}

func (t *ScheduleListTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "schedule_list",
		Category:    "scheduler",
		Description: "Lists scheduled alarms, cron tasks, smart schedules, and smart routines along with scheduler daemon stats.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"kind": {"type": "string", "enum": ["alarm", "schedule", "smart_schedule", "smart_routine"]},
				"status": {"type": "string", "enum": ["active", "paused", "ringing", "snoozed", "completed", "disabled"]}
			}
		}`,
		PromptUsageTip:     "Use schedule_list to inspect existing alarms, schedules, IDs, and next trigger times before modifying or deleting them.",
		Risk:               tools.RiskLow,
		RequiredCapability: "scheduler",
	}
}

func (t *ScheduleListTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}
	var args struct {
		Kind   string `json:"kind"`
		Status string `json:"status"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}

	items, err := t.svc.List(ctx, scheduler.ItemFilter{
		Kind:   scheduler.ItemKind(strings.ToLower(strings.TrimSpace(args.Kind))),
		Status: scheduler.ItemStatus(strings.ToLower(strings.TrimSpace(args.Status))),
	})
	if err != nil {
		return toolError(fmt.Sprintf("schedule_list failed: %v", err)), nil
	}
	stats, _ := t.svc.Stats(ctx)
	return toolJSON(map[string]interface{}{
		"count": len(items),
		"stats": stats,
		"items": items,
	})
}

// ScheduleHistoryTool inspects past execution attempts and deferred runs.
type ScheduleHistoryTool struct {
	svc ScheduleService
}

// NewScheduleHistoryTool constructs a schedule_history tool bound to svc.
func NewScheduleHistoryTool(svc ScheduleService) *ScheduleHistoryTool {
	return &ScheduleHistoryTool{svc: svc}
}

func (t *ScheduleHistoryTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:        "schedule_history",
		Category:    "scheduler",
		Description: "Retrieves execution history for scheduled items, including run status, deferrals, and output summaries.",
		ParameterSchema: `{
			"type": "object",
			"properties": {
				"item_id": {"type": "string", "description": "Optional scheduled item ID to filter history"},
				"limit": {"type": "integer", "description": "Maximum history records to return (default: 20)", "default": 20}
			}
		}`,
		PromptUsageTip:     "Use schedule_history to check when a schedule or routine last ran, whether it was deferred, or why it failed.",
		Risk:               tools.RiskLow,
		RequiredCapability: "scheduler",
	}
}

func (t *ScheduleHistoryTool) Execute(ctx context.Context, argsJSON string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}
	var args struct {
		ItemID string `json:"item_id"`
		Limit  int    `json:"limit"`
	}
	if errRes := decodeArgs(argsJSON, &args); errRes != nil {
		return errRes, nil
	}
	records, err := t.svc.History(ctx, args.ItemID, args.Limit)
	if err != nil {
		return toolError(fmt.Sprintf("schedule_history failed: %v", err)), nil
	}
	return toolJSON(map[string]interface{}{
		"count":   len(records),
		"history": records,
	})
}

// SchedulePresetsTool lists built-in smart routine and wellness presets.
type SchedulePresetsTool struct {
	svc ScheduleService
}

// NewSchedulePresetsTool constructs a schedule_presets tool bound to svc.
func NewSchedulePresetsTool(svc ScheduleService) *SchedulePresetsTool {
	return &SchedulePresetsTool{svc: svc}
}

func (t *SchedulePresetsTool) Metadata() tools.ToolMetadata {
	return tools.ToolMetadata{
		Name:               "schedule_presets",
		Category:           "scheduler",
		Description:        "Lists built-in smart routine and schedule presets (morning_briefing, assignment_radar, inbox_digest, evening_summary, break_coach).",
		ParameterSchema:    `{"type":"object","properties":{}}`,
		PromptUsageTip:     "Call schedule_presets to inspect ready-made routine IDs before calling schedule_create with preset_id.",
		Risk:               tools.RiskLow,
		RequiredCapability: "scheduler",
	}
}

func (t *SchedulePresetsTool) Execute(_ context.Context, _ string) (*tools.ToolResult, error) {
	if t.svc == nil {
		return toolError("scheduler service is not initialized"), nil
	}
	presets := t.svc.Presets()
	return toolJSON(map[string]interface{}{
		"count":   len(presets),
		"presets": presets,
	})
}
