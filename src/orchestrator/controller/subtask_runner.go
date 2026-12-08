package controller

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"assistant/src/gateway"
	"assistant/src/orchestrator/manifest"
	"assistant/src/orchestrator/planner"
	"assistant/src/orchestrator/router"
	"assistant/src/orchestrator/scheduler"
)

func (c *Controller) executeSubTask(
	ctx context.Context,
	sched *scheduler.TaskScheduler,
	t *planner.SubTask,
	turn TurnContext,
	accumulator *StringAccumulator,
	eventCh chan<- gateway.OutboundEvent,
) {
	subtaskStart := time.Now()
	_ = sched.MarkInProgress(t.ID)
	targetWorker := strings.ToLower(strings.TrimSpace(t.GetWorker()))

	subtaskTurnID := turn.TurnID
	if t.ID != "" {
		subtaskTurnID = fmt.Sprintf("%s_%s", turn.TurnID, t.ID)
	}

	untrack := c.trackInFlightTask(turn.SessionID, t.ID, targetWorker, t.InputContext)
	defer untrack()

	if err := c.validateSubtaskPreflight(ctx, sched, t, turn, subtaskTurnID, targetWorker, eventCh); err != nil {
		return
	}

	taskPrompt := c.buildTaskPrompt(t, sched, turn.Prompt)
	emitSubtaskStarted(turn, subtaskTurnID, targetWorker, t, taskPrompt, eventCh)

	output, err := c.executeWorkerStream(ctx, turn, subtaskTurnID, targetWorker, taskPrompt, accumulator, eventCh)
	durationMs := time.Since(subtaskStart).Milliseconds()

	if err != nil {
		_ = sched.MarkFailed(t.ID, err.Error())
		emitSubtaskFailed(turn, subtaskTurnID, targetWorker, t, durationMs, "", err.Error(), eventCh)
		c.runAfterInterceptors(ctx, t, SubtaskResult{Output: output, DurationMs: durationMs, Error: err})
		return
	}

	artifactPath := c.finalizeSubTaskOutput(t, output, sched, eventCh, turn.SessionID, subtaskTurnID, durationMs)
	c.runAfterInterceptors(ctx, t, SubtaskResult{Output: output, ArtifactPath: artifactPath, DurationMs: durationMs})
}

func (c *Controller) validateSubtaskPreflight(
	ctx context.Context,
	sched *scheduler.TaskScheduler,
	t *planner.SubTask,
	turn TurnContext,
	subtaskTurnID string,
	targetWorker string,
	eventCh chan<- gateway.OutboundEvent,
) error {
	if err := c.runBeforeInterceptors(ctx, t); err != nil {
		statusMsg := fmt.Sprintf("Subtask %s denied by interceptor: %v", t.ID, err)
		emitSubtaskRejected(sched, t, turn, subtaskTurnID, targetWorker, err.Error(), statusMsg, eventCh)
		return err
	}

	if err := c.verifyWorkerEnabled(t.ID, targetWorker); err != nil {
		emitSubtaskRejected(sched, t, turn, subtaskTurnID, targetWorker, err.Error(), err.Error(), eventCh)
		return err
	}

	eval := c.gatekeeper.Evaluate(targetWorker, turn.Trigger, turn.AllowedCapabilities)
	if !eval.Allowed {
		statusMsg := fmt.Sprintf("Subtask %s denied by safety gatekeeper: %s", t.ID, eval.Reason)
		emitSubtaskRejected(sched, t, turn, subtaskTurnID, targetWorker, eval.Reason, statusMsg, eventCh)
		return fmt.Errorf("%s", eval.Reason)
	}

	if eval.RequiresHITL && c.hitlRequester != nil {
		if !c.awaitSubtaskApproval(ctx, sched, t, turn, subtaskTurnID, targetWorker, eventCh) {
			return fmt.Errorf("subtask execution rejected by user or cancelled")
		}
	}
	return nil
}

func (c *Controller) runBeforeInterceptors(ctx context.Context, t *planner.SubTask) error {
	var beforeErr error
	c.interceptors.Range(func(_, value interface{}) bool {
		if interceptor, ok := value.(TaskInterceptor); ok {
			if err := interceptor.BeforeSubtask(ctx, t); err != nil {
				beforeErr = err
				return false
			}
		}
		return true
	})
	return beforeErr
}

func (c *Controller) runAfterInterceptors(ctx context.Context, t *planner.SubTask, result SubtaskResult) {
	c.interceptors.Range(func(_, value interface{}) bool {
		if interceptor, ok := value.(TaskInterceptor); ok {
			interceptor.AfterSubtask(ctx, t, &result)
		}
		return true
	})
}

func (c *Controller) verifyWorkerEnabled(taskID, targetWorker string) error {
	if targetWorker == "echo" || targetWorker == "system" || targetWorker == "config" {
		return nil
	}
	activeManifests, err := manifest.LoadActiveManifests(c.agentsConfigPath, "")
	if err != nil || len(activeManifests) == 0 {
		return nil
	}
	if _, isActive := activeManifests[targetWorker]; !isActive {
		return fmt.Errorf(
			"subtask %s requires worker %q which is currently disabled in config/agents.json. Please enable %q to execute this task",
			taskID, targetWorker, targetWorker,
		)
	}
	return nil
}

func (c *Controller) awaitSubtaskApproval(
	ctx context.Context,
	sched *scheduler.TaskScheduler,
	t *planner.SubTask,
	turn TurnContext,
	subtaskTurnID string,
	targetWorker string,
	eventCh chan<- gateway.OutboundEvent,
) bool {
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    subtaskTurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventPhaseChange,
		Phase:     gateway.PhaseWaitingApproval,
		AgentName: targetWorker,
		Timestamp: time.Now().UTC(),
		StatusMsg: fmt.Sprintf("Pausing execution. Subtask %s requires human approval.", t.ID),
	}

	completedOutputs := make(map[string]string)
	for _, st := range sched.GetSubtasks() {
		if st.Status == planner.StatusCompleted && st.Output != "" {
			completedOutputs[st.ID] = st.Output
		}
	}

	hitlReq := HITLRequest{
		SessionID:        turn.SessionID,
		TurnID:           subtaskTurnID,
		ToolName:         targetWorker,
		ArgsJSON:         fmt.Sprintf(`{"task_id":%q,"description":%q}`, t.ID, t.Description),
		EventChan:        eventCh,
		SubtaskID:        t.ID,
		Plan:             sched.GetPlan(),
		CompletedOutputs: completedOutputs,
		TurnContext:      &turn,
	}

	approved, err := c.hitlRequester.RequestHITL(ctx, hitlReq)
	if err != nil || !approved {
		const rejectReason = "subtask execution rejected by user or cancelled"
		_ = sched.MarkFailed(t.ID, rejectReason)
		eventCh <- gateway.OutboundEvent{
			SessionID: turn.SessionID,
			TurnID:    subtaskTurnID,
			TraceID:   turn.TraceID,
			Type:      gateway.EventSubtaskFailed,
			AgentName: targetWorker,
			Timestamp: time.Now().UTC(),
			StatusMsg: fmt.Sprintf("Subtask %s rejected or cancelled.", t.ID),
			Subtask: &gateway.SubtaskEventInfo{
				SubtaskID:   t.ID,
				Worker:      targetWorker,
				Description: t.Description,
				Status:      "FAILED",
				Error:       rejectReason,
			},
		}
		return false
	}

	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    subtaskTurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventPhaseChange,
		Phase:     gateway.PhaseExecuting,
		AgentName: targetWorker,
		Timestamp: time.Now().UTC(),
		StatusMsg: fmt.Sprintf("Human approval granted. Resuming execution of subtask %s.", t.ID),
	}
	return true
}

func (c *Controller) executeWorkerStream(
	ctx context.Context,
	turn TurnContext,
	subtaskTurnID string,
	targetWorker string,
	taskPrompt string,
	accumulator *StringAccumulator,
	eventCh chan<- gateway.OutboundEvent,
) (string, error) {
	if c.executor == nil {
		return "", fmt.Errorf("no turn executor configured for worker %q", targetWorker)
	}

	subtaskOutput := &StringAccumulator{}
	interceptorCh := make(chan gateway.OutboundEvent, 16)
	var forwardWg sync.WaitGroup
	forwardWg.Add(1)

	go func() {
		defer forwardWg.Done()
		for ev := range interceptorCh {
			if ev.TurnID == "" {
				ev.TurnID = subtaskTurnID
			}
			if ev.Type == gateway.EventTokenChunk && ev.TextDelta != "" {
				subtaskOutput.WriteString(ev.TextDelta)
				accumulator.WriteString(ev.TextDelta)
			}
			// Subtask execution completes a subtask, not the entire turn.
			if ev.Type == gateway.EventTurnComplete || ev.Type == gateway.EventTurnError {
				continue
			}
			eventCh <- ev
		}
	}()

	input := TurnExecutionInput{
		SessionID: turn.SessionID,
		TurnID:    subtaskTurnID,
		TraceID:   turn.TraceID,
		Channel:   turn.Channel,
		Decision: router.RouteDecision{
			Type:        router.RouteFastPath,
			TargetAgent: targetWorker,
			Prompt:      taskPrompt,
		},
		Prompt:        taskPrompt,
		Attachments:   turn.Attachments,
		History:       turn.History,
		Trigger:       turn.Trigger,
		AllowedCaps:   turn.AllowedCapabilities,
		HITLRequester: c.hitlRequester,
	}

	err := c.executor.Execute(ctx, input, interceptorCh)
	close(interceptorCh)
	forwardWg.Wait()

	return subtaskOutput.String(), err
}

func (c *Controller) buildTaskPrompt(t *planner.SubTask, sched *scheduler.TaskScheduler, userGoal string) string {
	if strings.EqualFold(t.GetWorker(), "summarizer") {
		return c.BuildSummarizerPrompt(userGoal, sched, "")
	}

	prompt := t.Description
	trimmedGoal := strings.TrimSpace(userGoal)
	if trimmedGoal != "" && !strings.EqualFold(trimmedGoal, strings.TrimSpace(t.Description)) {
		prompt += fmt.Sprintf("\n\nOriginal User Request: %s", trimmedGoal)
	}

	depOutputs := sched.GetDependencyOutputs(t.ID)
	if len(depOutputs) > 0 {
		var depContext strings.Builder
		depContext.WriteString("\n\n--- Input from Prerequisite Subtasks ---")
		for depID, out := range depOutputs {
			depContext.WriteString(fmt.Sprintf("\n[%s Result]:\n%s", depID, out))
		}
		prompt += depContext.String()
	}
	return prompt
}
