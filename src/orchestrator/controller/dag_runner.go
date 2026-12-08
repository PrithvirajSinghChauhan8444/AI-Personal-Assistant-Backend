package controller

import (
	"context"
	"fmt"
	"sync"
	"time"

	"assistant/src/gateway"
	"assistant/src/orchestrator/planner"
	"assistant/src/orchestrator/scheduler"
)

type inFlightTaskInfo struct {
	startedAt    time.Time
	worker       string
	inputContext map[string]interface{}
}

type activeDAGContext struct {
	sessionID     string
	turnID        string
	sched         *scheduler.TaskScheduler
	inFlightTasks map[string]*inFlightTaskInfo
	inFlightMu    sync.RWMutex
}

// GetDAGSnapshot retrieves the live topological execution graph of the active turn for a session.
func (c *Controller) GetDAGSnapshot(sessionID string) (*DAGExecutionSnapshot, error) {
	dagRaw, ok := c.activeDAGs.Load(sessionID)
	if !ok {
		return nil, ErrNoActiveDAG
	}
	dagCtx := dagRaw.(*activeDAGContext)
	plan := dagCtx.sched.GetPlan()
	if plan == nil {
		return nil, ErrNoActiveDAG
	}

	subtasks := dagCtx.sched.GetSubtasks()
	snapshot := &DAGExecutionSnapshot{
		PlanID:         plan.PlanID,
		PrimaryGoal:    plan.PrimaryGoal,
		TotalTasks:     len(subtasks),
		DependencyTree: make(map[string][]string),
	}

	dagCtx.inFlightMu.RLock()
	defer dagCtx.inFlightMu.RUnlock()

	for _, st := range subtasks {
		snapshot.DependencyTree[st.ID] = st.DependsOn
		switch st.Status {
		case planner.StatusCompleted:
			snapshot.CompletedTasks++
		case planner.StatusFailed, planner.StatusAborted:
			snapshot.FailedTasks++
		case planner.StatusPending:
			snapshot.PendingTasks = append(snapshot.PendingTasks, st.ID)
		case planner.StatusInProgress:
			snapshot.InFlightTasks = append(snapshot.InFlightTasks, buildInFlightSnapshot(st, dagCtx.inFlightTasks[st.ID]))
		}
	}

	return snapshot, nil
}

func buildInFlightSnapshot(st planner.SubTask, info *inFlightTaskInfo) InFlightTaskSnapshot {
	snap := InFlightTaskSnapshot{
		SubtaskID: st.ID,
		Worker:    st.GetWorker(),
	}
	if info == nil {
		return snap
	}
	snap.ElapsedMs = time.Since(info.startedAt).Milliseconds()
	snap.InputContext = info.inputContext
	if info.worker != "" {
		snap.Worker = info.worker
	}
	return snap
}

func (c *Controller) registerActiveDAG(sessionID, turnID string, sched *scheduler.TaskScheduler) func() {
	dagCtx := &activeDAGContext{
		sessionID:     sessionID,
		turnID:        turnID,
		sched:         sched,
		inFlightTasks: make(map[string]*inFlightTaskInfo),
	}
	c.activeDAGs.Store(sessionID, dagCtx)
	return func() {
		c.activeDAGs.Delete(sessionID)
	}
}

func (c *Controller) trackInFlightTask(sessionID, taskID, worker string, inputCtx map[string]interface{}) func() {
	dagRaw, ok := c.activeDAGs.Load(sessionID)
	if !ok {
		return func() {}
	}
	dagCtx := dagRaw.(*activeDAGContext)
	dagCtx.inFlightMu.Lock()
	dagCtx.inFlightTasks[taskID] = &inFlightTaskInfo{
		startedAt:    time.Now(),
		worker:       worker,
		inputContext: inputCtx,
	}
	dagCtx.inFlightMu.Unlock()

	return func() {
		dagCtx.inFlightMu.Lock()
		delete(dagCtx.inFlightTasks, taskID)
		dagCtx.inFlightMu.Unlock()
	}
}

func (c *Controller) executeScheduledDAG(
	ctx context.Context,
	sched *scheduler.TaskScheduler,
	turn TurnContext,
	accumulator *StringAccumulator,
	eventCh chan<- gateway.OutboundEvent,
) {
	for !sched.IsComplete() {
		readyTasks := sched.GetExecutableTasks()
		if len(readyTasks) == 0 {
			break
		}

		var wg sync.WaitGroup
		for _, task := range readyTasks {
			wg.Add(1)
			go func(t *planner.SubTask) {
				defer wg.Done()
				c.executeSubTask(ctx, sched, t, turn, accumulator, eventCh)
			}(task)
		}
		wg.Wait()
	}
}

func (c *Controller) emitExecutionStarted(
	turn TurnContext,
	subtaskCount int,
	resumed bool,
	eventCh chan<- gateway.OutboundEvent,
) {
	statusMsg := fmt.Sprintf("Walking DAG and dispatching %d subtask(s)...", subtaskCount)
	if resumed {
		statusMsg = fmt.Sprintf("Resuming DAG execution from checkpoint for %d subtask(s)...", subtaskCount)
	}
	now := time.Now().UTC()
	eventCh <- gateway.OutboundEvent{
		SessionID: turn.SessionID,
		TurnID:    turn.TurnID,
		TraceID:   turn.TraceID,
		Type:      gateway.EventPhaseChange,
		Phase:     gateway.PhaseExecuting,
		AgentName: "Scheduler",
		Timestamp: now,
		StatusMsg: statusMsg,
	}
	if !resumed {
		eventCh <- gateway.OutboundEvent{
			SessionID: turn.SessionID,
			TurnID:    turn.TurnID,
			TraceID:   turn.TraceID,
			Type:      gateway.EventStatusUpdate,
			AgentName: "Scheduler",
			Timestamp: now,
			StatusMsg: statusMsg,
		}
	}
}
