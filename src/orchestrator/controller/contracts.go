package controller

import (
	"context"
	"errors"
	"sync"

	"assistant/src/gateway"
	"assistant/src/orchestrator/planner"
	"assistant/src/orchestrator/router"
	"assistant/src/orchestrator/safety"
	"assistant/src/orchestrator/session"
)

// ErrNoActiveDAG is returned when a session has no currently executing DAG.
var ErrNoActiveDAG = errors.New("no active DAG found for session")

// TurnContext provides the execution context forwarded from the Host to the Controller.
type TurnContext struct {
	SessionID           string
	TurnID              string
	TraceID             string
	Channel             gateway.ClientType
	Prompt              string
	Attachments         []gateway.MediaAttachment
	TargetAgent         string
	Trigger             gateway.TriggerType
	AllowedCapabilities []string
	History             []session.ChatMessage
}

// TurnExecutionInput encapsulates the resolved execution context passed to a TurnExecutor.
type TurnExecutionInput struct {
	SessionID     string
	TurnID        string
	TraceID       string
	Channel       gateway.ClientType
	Decision      router.RouteDecision
	Prompt        string
	Attachments   []gateway.MediaAttachment
	History       []session.ChatMessage
	Trigger       gateway.TriggerType
	AllowedCaps   []string
	HITLRequester HITLRequester
}

// TurnExecutor defines the contract for executing worker cognitive turns.
type TurnExecutor interface {
	Execute(ctx context.Context, input TurnExecutionInput, eventCh chan<- gateway.OutboundEvent) error
}

// HITLRequest encapsulates the data needed for interactive human approval.
type HITLRequest struct {
	SessionID        string
	TurnID           string
	ToolName         string
	Reason           string
	ArgsJSON         string
	RequiresSecret   bool
	SecretPrompt     string
	EventChan        chan<- gateway.OutboundEvent
	SubtaskID        string
	Plan             *planner.TaskPlan
	CompletedOutputs map[string]string
	TurnContext      *TurnContext
}

// HITLRequester defines the contract for pausing execution and requesting human approval.
type HITLRequester interface {
	RequestHITL(ctx context.Context, req HITLRequest) (bool, error)
}

// SubtaskResult encapsulates execution outputs for interceptor hooks.
type SubtaskResult struct {
	Output       string
	ArtifactPath string
	DurationMs   int64
	Error        error
}

// TaskInterceptor defines modular pre- and post-execution hooks for subtasks.
type TaskInterceptor interface {
	BeforeSubtask(ctx context.Context, task *planner.SubTask) error
	AfterSubtask(ctx context.Context, task *planner.SubTask, result *SubtaskResult)
}

// OutputSpillover offloads oversized subtask outputs to disk artifacts.
type OutputSpillover interface {
	Process(content string) (output string, artifactPath string, spilled bool, err error)
}

// InFlightTaskSnapshot captures the live execution status of an active subtask.
type InFlightTaskSnapshot struct {
	SubtaskID    string                 `json:"subtask_id"`
	Worker       string                 `json:"worker"`
	ElapsedMs    int64                  `json:"elapsed_ms"`
	InputContext map[string]interface{} `json:"input_context,omitempty"`
}

// DAGExecutionSnapshot represents a point-in-time state of the topological execution graph.
type DAGExecutionSnapshot struct {
	PlanID         string                 `json:"plan_id"`
	PrimaryGoal    string                 `json:"primary_goal"`
	TotalTasks     int                    `json:"total_tasks"`
	CompletedTasks int                    `json:"completed_tasks"`
	FailedTasks    int                    `json:"failed_tasks"`
	InFlightTasks  []InFlightTaskSnapshot `json:"in_flight_tasks"`
	PendingTasks   []string               `json:"pending_tasks"`
	DependencyTree map[string][]string    `json:"dependency_tree"`
}

// CheckpointTurnState represents the full serializable state of a turn paused for approval.
type CheckpointTurnState struct {
	SessionID        string            `json:"session_id"`
	TurnID           string            `json:"turn_id"`
	SubtaskID        string            `json:"subtask_id"`
	ToolName         string            `json:"tool_name"`
	ArgsJSON         string            `json:"args_json"`
	Plan             *planner.TaskPlan `json:"plan"`
	CompletedOutputs map[string]string `json:"completed_outputs"`
	TurnContext      *TurnContext      `json:"turn_context"`
}

// Config configures the Controller and its collaborators.
type Config struct {
	Manager          *planner.ManagerAgent
	Gatekeeper       *safety.Gatekeeper
	Executor         TurnExecutor
	Spillover        OutputSpillover
	HITLRequester    HITLRequester
	PromptFilePath   string
	AgentsConfigPath string
}

// StringAccumulator provides a thread-safe buffer for streamed turn text.
type StringAccumulator struct {
	mu  sync.Mutex
	buf []byte
}

// WriteString appends s to the buffer safely across concurrent workers.
func (sa *StringAccumulator) WriteString(s string) {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	sa.buf = append(sa.buf, s...)
}

// String returns the accumulated string snapshot.
func (sa *StringAccumulator) String() string {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	return string(sa.buf)
}
