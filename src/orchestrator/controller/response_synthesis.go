package controller

import (
	"fmt"
	"strings"
	"time"

	"assistant/src/gateway"
	"assistant/src/orchestrator/manifest"
	"assistant/src/orchestrator/planner"
	"assistant/src/orchestrator/scheduler"
)

func selectFinalResponse(plan *planner.TaskPlan, accumulated string) string {
	if plan != nil {
		for i := len(plan.SubTasks) - 1; i >= 0; i-- {
			st := plan.SubTasks[i]
			if strings.EqualFold(st.GetWorker(), "summarizer") && st.Status == planner.StatusCompleted && strings.TrimSpace(st.Output) != "" {
				return st.Output
			}
		}
	}
	if strings.TrimSpace(accumulated) != "" {
		return accumulated
	}
	return collectCompletedSubtaskOutputs(plan)
}

func collectCompletedSubtaskOutputs(plan *planner.TaskPlan) string {
	if plan == nil {
		return ""
	}
	var outputs []string
	var singleOutput string
	for _, st := range plan.SubTasks {
		if strings.EqualFold(st.GetWorker(), "summarizer") {
			continue
		}
		trimmed := strings.TrimSpace(st.Output)
		if st.Status == planner.StatusCompleted && trimmed != "" {
			singleOutput = trimmed
			outputs = append(outputs, fmt.Sprintf("[%s (%s)]: %s", st.ID, st.GetWorker(), trimmed))
		}
	}
	if len(outputs) == 0 {
		return ""
	}
	if len(outputs) == 1 {
		return singleOutput
	}
	return strings.Join(outputs, "\n\n")
}

func collectFailedSubtaskErrors(plan *planner.TaskPlan) string {
	if plan == nil {
		return ""
	}
	var errs []string
	for _, st := range plan.SubTasks {
		if st.Status != planner.StatusFailed && st.Status != planner.StatusAborted {
			continue
		}
		errMsg := strings.TrimSpace(st.Error)
		if errMsg == "" {
			errMsg = "subtask failed without error details"
		}
		errs = append(errs, fmt.Sprintf("[%s (@%s)]: %s", st.ID, st.GetWorker(), errMsg))
	}
	return strings.Join(errs, "\n")
}

func hasOnlyFailedSubtasks(plan *planner.TaskPlan, accumulated string) (string, bool) {
	if strings.TrimSpace(accumulated) != "" || collectCompletedSubtaskOutputs(plan) != "" {
		return "", false
	}
	if plan != nil {
		for _, st := range plan.SubTasks {
			if st.Status == planner.StatusCompleted && strings.TrimSpace(st.Output) != "" {
				return "", false
			}
		}
	}
	errSummary := collectFailedSubtaskErrors(plan)
	return errSummary, errSummary != ""
}

func emitTurnFailed(
	turn TurnContext,
	errSummary string,
	durationMs int64,
	eventCh chan<- gateway.OutboundEvent,
) {
	now := time.Now().UTC()
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    turn.TurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventPhaseChange,
		Phase:     gateway.PhaseFailed,
		AgentName: "Orchestrator",
		Timestamp: now,
		StatusMsg: fmt.Sprintf("Turn failed after %dms.", durationMs),
	}
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    turn.TurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventTurnError,
		AgentName: "Orchestrator",
		Timestamp: now,
		TextDelta: errSummary,
		Error:     errSummary,
	}
}

func emitFallbackTokenIfSilent(
	turn TurnContext,
	plan *planner.TaskPlan,
	accumulated string,
	finalResponse string,
	eventCh chan<- gateway.OutboundEvent,
) {
	if strings.TrimSpace(accumulated) != "" || strings.TrimSpace(finalResponse) == "" {
		return
	}
	agentName := "Orchestrator"
	if plan != nil {
		for i := len(plan.SubTasks) - 1; i >= 0; i-- {
			st := plan.SubTasks[i]
			if st.Status == planner.StatusCompleted && st.GetWorker() != "" {
				agentName = st.GetWorker()
				break
			}
		}
	}
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    turn.TurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventTokenChunk,
		AgentName: agentName,
		Timestamp: time.Now().UTC(),
		TextDelta: finalResponse,
	}
}

func emitTurnCompletion(
	turn TurnContext,
	finalResponse string,
	statusMsg string,
	durationMs int64,
	eventCh chan<- gateway.OutboundEvent,
) {
	now := time.Now().UTC()
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    turn.TurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventPhaseChange,
		Phase:     gateway.PhaseCompleted,
		AgentName: "Orchestrator",
		Timestamp: now,
		StatusMsg: statusMsg,
	}

	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    turn.TurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventTurnComplete,
		AgentName: "Orchestrator",
		Timestamp: now,
		Metrics: &gateway.TurnMetrics{
			ModelName:        "layer2-orchestrator",
			PromptTokens:     int32(len(turn.Prompt) / 4),
			CompletionTokens: int32(len(finalResponse) / 4),
			TotalDurationMs:  durationMs,
		},
	}
}

// IsSummarizerEnabled verifies whether the summarizer agent is active in configuration.
func (c *Controller) IsSummarizerEnabled() bool {
	cfgPath := c.agentsConfigPath
	if cfgPath == "" {
		cfgPath = "config/agents.json"
	}
	manifests, err := manifest.LoadActiveManifests(cfgPath, "")
	if err != nil {
		return false
	}
	_, enabled := manifests["summarizer"]
	return enabled
}

func (c *Controller) shouldAppendTerminalSummarizer(plan *planner.TaskPlan, turn TurnContext) bool {
	if !c.IsSummarizerEnabled() || strings.EqualFold(turn.TargetAgent, "summarizer") {
		return false
	}
	// Single-subtask plans already produce a direct worker response without an extra LLM round-trip.
	if plan == nil || len(plan.SubTasks) <= 1 {
		return false
	}
	lastTask := plan.SubTasks[len(plan.SubTasks)-1]
	return !strings.EqualFold(lastTask.GetWorker(), "summarizer")
}

func (c *Controller) appendTerminalSummarizerIfEnabled(plan *planner.TaskPlan, turn TurnContext) {
	if !c.shouldAppendTerminalSummarizer(plan, turn) {
		return
	}

	depIDs := make([]string, 0, len(plan.SubTasks))
	for _, st := range plan.SubTasks {
		depIDs = append(depIDs, st.ID)
	}

	summaryTaskID := fmt.Sprintf("task_%d", len(plan.SubTasks)+1)
	plan.SubTasks = append(plan.SubTasks, planner.SubTask{
		ID:               summaryTaskID,
		Description:      fmt.Sprintf("Synthesize and summarize the results of all previous subtasks for the user's primary goal: %s", plan.PrimaryGoal),
		AssignedWorker:   "summarizer",
		AssignedAgent:    "summarizer",
		DependsOn:        depIDs,
		Status:           planner.StatusPending,
		ConfidenceScore:  1.0,
		ConfidenceReason: "Terminal DAG synthesis subtask",
	})
}

// BuildSummarizerPrompt constructs a concise synthesis prompt from executed subtask outputs.
func (c *Controller) BuildSummarizerPrompt(
	userGoal string,
	sched *scheduler.TaskScheduler,
	rawAccumulated string,
) string {
	var sb strings.Builder
	sb.WriteString("User Primary Goal:\n")
	sb.WriteString(userGoal)
	sb.WriteString("\n\nExecution Results:\n")

	subtasks := sched.GetSubtasks()
	if len(subtasks) > 0 {
		for _, st := range subtasks {
			if strings.EqualFold(st.GetWorker(), "summarizer") {
				continue
			}
			sb.WriteString(fmt.Sprintf("- Subtask %s (@%s): %s\n", st.ID, st.GetWorker(), st.Description))
			sb.WriteString(fmt.Sprintf("  Status: %s\n", st.Status))
			if st.Output != "" {
				sb.WriteString(fmt.Sprintf("  Output: %s\n", st.Output))
			}
			if st.Error != "" {
				sb.WriteString(fmt.Sprintf("  Error: %s\n", st.Error))
			}
		}
	} else if strings.TrimSpace(rawAccumulated) != "" {
		sb.WriteString(rawAccumulated)
		sb.WriteString("\n")
	} else {
		sb.WriteString("Tasks executed successfully with no textual output.\n")
	}

	return sb.String()
}
