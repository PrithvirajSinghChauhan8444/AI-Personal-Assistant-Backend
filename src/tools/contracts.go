package tools

import (
	"context"
)

// RiskLevel defines the risk tier of a tool, driving HITL gates and execution permissions.
type RiskLevel string

const (
	// RiskLow represents read-only operations with no destructive side effects.
	RiskLow RiskLevel = "LOW"

	// RiskMedium represents non-destructive mutations (e.g. writing workspace files, creating drafts).
	RiskMedium RiskLevel = "MEDIUM"

	// RiskHigh represents critical mutations or OS commands requiring explicit authorization.
	RiskHigh RiskLevel = "HIGH"
)

// ToolMetadata encapsulates the cognitive contract exposed to agents and language models.
type ToolMetadata struct {
	Name               string    `json:"name"`
	Category           string    `json:"category"`
	Description        string    `json:"description"`
	ParameterSchema    string    `json:"parameter_schema"`
	PromptUsageTip     string    `json:"prompt_usage_tip"`
	Risk               RiskLevel `json:"risk"`
	RequiredCapability string    `json:"required_capability"`
}

// MediaAttachment represents a multimodal media file returned by a tool.
type MediaAttachment struct {
	Path     string `json:"path,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	Filename string `json:"filename,omitempty"`
	URL      string `json:"url,omitempty"`
}

// ToolResult standardizes execution outputs across all native and external tools.
type ToolResult struct {
	CallID       string            `json:"call_id"`
	Stdout       string            `json:"stdout"`
	Stderr       string            `json:"stderr,omitempty"`
	ExitCode     int               `json:"exit_code"`
	IsError      bool              `json:"is_error"`
	DurationMs   int64             `json:"duration_ms"`
	ArtifactPath string            `json:"artifact_path,omitempty"`
	Attachments  []MediaAttachment `json:"attachments,omitempty"`
}

// Tool represents a self-describing, natively executable capability.
type Tool interface {
	Metadata() ToolMetadata
	Execute(ctx context.Context, argsJSON string) (*ToolResult, error)
}

type executionContextKey struct{}

// ExecutionContext carries session and turn metadata into native tool implementations.
type ExecutionContext struct {
	SessionID string
	TurnID    string
	CallID    string
}

// WithExecutionContext attaches ExecutionContext metadata to ctx.
func WithExecutionContext(ctx context.Context, execCtx ExecutionContext) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, executionContextKey{}, execCtx)
}

// ExecutionContextFrom extracts ExecutionContext metadata from ctx if present.
func ExecutionContextFrom(ctx context.Context) (ExecutionContext, bool) {
	if ctx == nil {
		return ExecutionContext{}, false
	}
	execCtx, ok := ctx.Value(executionContextKey{}).(ExecutionContext)
	return execCtx, ok
}

type sudoSecretContextKey struct{}

// WithSudoSecret attaches a transient sudo password to ctx for single-use elevation.
func WithSudoSecret(ctx context.Context, secret string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, sudoSecretContextKey{}, secret)
}

// SudoSecretFrom extracts the transient sudo password from ctx if present.
func SudoSecretFrom(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	secret, ok := ctx.Value(sudoSecretContextKey{}).(string)
	return secret, ok && secret != ""
}
