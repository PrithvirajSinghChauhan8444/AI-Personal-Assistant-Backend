package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"assistant/src/tools"
)

const confirmationStatusRequired = "confirmation_required"

// ToolConfirmationRequest describes a destructive tool call awaiting human approval.
type ToolConfirmationRequest struct {
	SessionID      string
	TurnID         string
	CallID         string
	ToolName       string
	ArgsJSON       string
	Reason         string
	Command        string
	Tier           string
	RequiresSecret bool
}

// ToolConfirmationDecision captures the human approval choice and any transient secret.
type ToolConfirmationDecision struct {
	Approved bool
	Secret   string
}

// ToolConfirmationHandler requests human approval for a challenged tool call.
type ToolConfirmationHandler func(ctx context.Context, req ToolConfirmationRequest) (ToolConfirmationDecision, error)

// TurnOptions configures per-turn execution hooks on the supervisor.
type TurnOptions struct {
	ConfirmationHandler ToolConfirmationHandler
}

type confirmationChallenge struct {
	Status         string `json:"status"`
	Tier           string `json:"tier"`
	Reason         string `json:"reason"`
	Command        string `json:"command"`
	ConfirmationID string `json:"confirmation_id"`
	RequiresSecret bool   `json:"requires_secret"`
	Message        string `json:"message"`
}

func parseConfirmationChallenge(res *tools.ToolResult) (confirmationChallenge, bool) {
	if res == nil || res.IsError || !strings.Contains(res.Stdout, confirmationStatusRequired) {
		return confirmationChallenge{}, false
	}

	var challenge confirmationChallenge
	if err := json.Unmarshal([]byte(res.Stdout), &challenge); err != nil {
		return confirmationChallenge{}, false
	}
	if challenge.Status != confirmationStatusRequired || challenge.ConfirmationID == "" {
		return confirmationChallenge{}, false
	}
	return challenge, true
}

func injectConfirmationID(argsJSON, confirmationID string) (string, error) {
	args := make(map[string]any)
	trimmed := strings.TrimSpace(argsJSON)
	if trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &args); err != nil {
			return "", fmt.Errorf("invalid tool arguments json: %w", err)
		}
	}
	args["confirmation_id"] = confirmationID

	encoded, err := json.Marshal(args)
	if err != nil {
		return "", fmt.Errorf("failed to encode confirmed tool arguments: %w", err)
	}
	return string(encoded), nil
}

func failedToolResult(callID, message string) *tools.ToolResult {
	return &tools.ToolResult{
		CallID:   callID,
		IsError:  true,
		ExitCode: 1,
		Stderr:   message,
	}
}
