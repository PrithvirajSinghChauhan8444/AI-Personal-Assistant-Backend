package controller

import (
	"fmt"
	"time"

	"assistant/src/gateway"
	"assistant/src/orchestrator/planner"
	"assistant/src/orchestrator/scheduler"
)

func (c *Controller) finalizeSubTaskOutput(
	t *planner.SubTask,
	rawOutput string,
	sched *scheduler.TaskScheduler,
	eventCh chan<- gateway.OutboundEvent,
	sessionID string,
	subtaskTurnID string,
	durationMs int64,
) string {
	targetWorker := t.GetWorker()
	if c.spillover != nil {
		if finalOutput, artifactPath, spilled, spillErr := c.spillover.Process(rawOutput); spillErr == nil && spilled {
			emitSpilledSubtaskCompletion(t, finalOutput, artifactPath, sched, eventCh, sessionID, subtaskTurnID, targetWorker, durationMs)
			return artifactPath
		}
	}

	if rawOutput == "" {
		rawOutput = "completed successfully"
	}
	_ = sched.MarkCompleted(t.ID, rawOutput)

	now := time.Now().UTC()
	eventCh <- gateway.OutboundEvent{
		SessionID: sessionID,
		TurnID:    subtaskTurnID,
		Type:      gateway.EventSubtaskComplete,
		AgentName: targetWorker,
		Timestamp: now,
		StatusMsg: fmt.Sprintf("Subtask %s completed successfully.", t.ID),
		Subtask: &gateway.SubtaskEventInfo{
			SubtaskID:   t.ID,
			Worker:      targetWorker,
			Description: t.Description,
			Status:      "COMPLETED",
			Output:      rawOutput,
			DurationMs:  durationMs,
		},
	}
	eventCh <- gateway.OutboundEvent{
		SessionID: sessionID,
		TurnID:    subtaskTurnID,
		Type:      gateway.EventStatusUpdate,
		AgentName: targetWorker,
		Timestamp: now,
		StatusMsg: fmt.Sprintf("Subtask %s completed successfully.", t.ID),
	}
	return ""
}

func emitSpilledSubtaskCompletion(
	t *planner.SubTask,
	finalOutput string,
	artifactPath string,
	sched *scheduler.TaskScheduler,
	eventCh chan<- gateway.OutboundEvent,
	sessionID string,
	subtaskTurnID string,
	targetWorker string,
	durationMs int64,
) {
	now := time.Now().UTC()
	eventCh <- gateway.OutboundEvent{
		SessionID: sessionID,
		TurnID:    subtaskTurnID,
		Type:      gateway.EventStatusUpdate,
		AgentName: targetWorker,
		Timestamp: now,
		StatusMsg: fmt.Sprintf("Subtask output spilled to artifact pointer: %s", artifactPath),
	}
	_ = sched.MarkCompleted(t.ID, finalOutput)
	eventCh <- gateway.OutboundEvent{
		SessionID: sessionID,
		TurnID:    subtaskTurnID,
		Type:      gateway.EventSubtaskComplete,
		AgentName: targetWorker,
		Timestamp: now,
		StatusMsg: fmt.Sprintf("Subtask %s completed (spilled to artifact).", t.ID),
		Subtask: &gateway.SubtaskEventInfo{
			SubtaskID:    t.ID,
			Worker:       targetWorker,
			Description:  t.Description,
			Status:       "COMPLETED",
			Output:       finalOutput,
			ArtifactPath: artifactPath,
			DurationMs:   durationMs,
		},
	}
}

func emitSubtaskStarted(
	turn TurnContext,
	subtaskTurnID string,
	targetWorker string,
	t *planner.SubTask,
	taskPrompt string,
	eventCh chan<- gateway.OutboundEvent,
) {
	now := time.Now().UTC()
	statusMsg := fmt.Sprintf("Executing subtask %s: %s", t.ID, t.Description)
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    subtaskTurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventSubtaskStart,
		AgentName: targetWorker,
		Timestamp: now,
		StatusMsg: statusMsg,
		Subtask: &gateway.SubtaskEventInfo{
			SubtaskID:    t.ID,
			Worker:       targetWorker,
			Description:  t.Description,
			Status:       "IN_PROGRESS",
			DependsOn:    t.DependsOn,
			InputPrompt:  taskPrompt,
			InputContext: t.InputContext,
		},
	}
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    subtaskTurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventStatusUpdate,
		AgentName: targetWorker,
		Timestamp: now,
		StatusMsg: statusMsg,
	}
}

func emitSubtaskFailed(
	turn TurnContext,
	subtaskTurnID string,
	targetWorker string,
	t *planner.SubTask,
	durationMs int64,
	statusMsg string,
	reason string,
	eventCh chan<- gateway.OutboundEvent,
) {
	if statusMsg == "" {
		statusMsg = fmt.Sprintf("Subtask %s failed: %s", t.ID, reason)
	}
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    subtaskTurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventSubtaskFailed,
		AgentName: targetWorker,
		Timestamp: time.Now().UTC(),
		StatusMsg: statusMsg,
		Error:     reason,
		Subtask: &gateway.SubtaskEventInfo{
			SubtaskID:   t.ID,
			Worker:      targetWorker,
			Description: t.Description,
			Status:      "FAILED",
			DurationMs:  durationMs,
			Error:       reason,
		},
	}
}

func emitSubtaskRejected(
	sched *scheduler.TaskScheduler,
	t *planner.SubTask,
	turn TurnContext,
	subtaskTurnID string,
	targetWorker string,
	reason string,
	statusMsg string,
	eventCh chan<- gateway.OutboundEvent,
) {
	_ = sched.MarkFailed(t.ID, reason)
	emitSubtaskFailed(turn, subtaskTurnID, targetWorker, t, 0, statusMsg, reason, eventCh)
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    subtaskTurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventTurnError,
		AgentName: targetWorker,
		Timestamp: time.Now().UTC(),
		Error:     reason,
	}
}
