package notifytools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"assistant/src/notify"
	"assistant/src/tools"
)

// NotifyService abstracts OS desktop toast and alarm alert dispatch for native tools.
type NotifyService interface {
	SendToast(ctx context.Context, req notify.ToastRequest) (notify.ToastResult, error)
	TriggerAlarm(ctx context.Context, req notify.AlarmAlertRequest) (notify.AlarmAlertResult, error)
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
