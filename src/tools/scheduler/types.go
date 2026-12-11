package schedulertools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"assistant/src/scheduler"
	"assistant/src/tools"
)

// ScheduleService abstracts scheduler daemon operations for native agent tools.
type ScheduleService interface {
	Create(ctx context.Context, input scheduler.CreateItemInput) (*scheduler.ScheduledItem, error)
	Get(ctx context.Context, id string) (*scheduler.ScheduledItem, error)
	List(ctx context.Context, filter scheduler.ItemFilter) ([]scheduler.ScheduledItem, error)
	Update(ctx context.Context, id string, patch scheduler.UpdateItemInput) (*scheduler.ScheduledItem, error)
	Delete(ctx context.Context, id string) error
	TriggerNow(ctx context.Context, id string) (*scheduler.RunRecord, error)
	Snooze(ctx context.Context, id string, minutes int) (*scheduler.ScheduledItem, error)
	Dismiss(ctx context.Context, id string) (*scheduler.ScheduledItem, error)
	History(ctx context.Context, itemID string, limit int) ([]scheduler.RunRecord, error)
	Stats(ctx context.Context) (scheduler.SchedulerStats, error)
	Presets() []scheduler.RoutinePreset
}

func decodeArgs(argsJSON string, target interface{}) *tools.ToolResult {
	trimmed := strings.TrimSpace(argsJSON)
	if trimmed == "" {
		trimmed = "{}"
	}
	if err := json.Unmarshal([]byte(trimmed), target); err != nil {
		return toolError(fmt.Sprintf("invalid JSON arguments: %v", err))
	}
	return nil
}

func toolJSON(payload interface{}) (*tools.ToolResult, error) {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return toolError(fmt.Sprintf("failed to encode tool response: %v", err)), nil
	}
	return &tools.ToolResult{Stdout: string(raw), ExitCode: 0}, nil
}

func toolError(msg string) *tools.ToolResult {
	return &tools.ToolResult{
		IsError:  true,
		ExitCode: 1,
		Stderr:   msg,
	}
}

func parseRunAtValue(raw string, inSeconds, inMinutes int, tz string) (*time.Time, error) {
	if inSeconds > 0 {
		t := time.Now().UTC().Add(time.Duration(inSeconds) * time.Second)
		return &t, nil
	}
	if inMinutes > 0 {
		t := time.Now().UTC().Add(time.Duration(inMinutes) * time.Minute)
		return &t, nil
	}
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil, nil
	}
	if strings.HasPrefix(clean, "+") {
		dur, err := time.ParseDuration(strings.TrimPrefix(clean, "+"))
		if err != nil {
			return nil, fmt.Errorf("invalid relative run_at %q: %w", raw, err)
		}
		t := time.Now().UTC().Add(dur)
		return &t, nil
	}
	if parsed, err := time.Parse(time.RFC3339, clean); err == nil {
		utc := parsed.UTC()
		return &utc, nil
	}
	loc, err := scheduler.ResolveLocation(tz)
	if err != nil {
		return nil, err
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04", "15:04"} {
		if parsed, err := time.ParseInLocation(layout, clean, loc); err == nil {
			if layout == "15:04" {
				now := time.Now().In(loc)
				candidate := time.Date(now.Year(), now.Month(), now.Day(), parsed.Hour(), parsed.Minute(), 0, 0, loc)
				if !candidate.After(now) {
					candidate = candidate.Add(24 * time.Hour)
				}
				utc := candidate.UTC()
				return &utc, nil
			}
			utc := parsed.UTC()
			return &utc, nil
		}
	}
	return nil, fmt.Errorf("cannot parse run_at %q: expected RFC3339, 'YYYY-MM-DD HH:MM', 'HH:MM', or '+15m'", raw)
}
