package config

import (
	"context"

	"assistant/src/tools"
)

// AgentInfo summarizes an agent's runtime configuration and status.
type AgentInfo struct {
	Identifier    string   `json:"identifier"`
	DisplayName   string   `json:"display_name"`
	Enabled       bool     `json:"enabled"`
	IsCore        bool     `json:"is_core"`
	AssignedModel string   `json:"assigned_model"`
	ModelOverride *string  `json:"model_override,omitempty"`
	Capabilities  []string `json:"capabilities,omitempty"`
	DeclaredTools []string `json:"declared_tools,omitempty"`
	ConfigPath    string   `json:"config_path,omitempty"`
}

// ModelInfo summarizes a selectable LLM model.
type ModelInfo struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
	Description string `json:"description,omitempty"`
}

// AgentControlPlane abstracts Layer 1 agent catalog and model configuration operations.
type AgentControlPlane interface {
	ListAgents() ([]AgentInfo, error)
	SetAgentStatus(agentID string, enabled bool) error
	UpdateAgentModel(agentID string, modelName string) error
	UpdateAgentParams(agentID string, temperature *float64, maxIterations *int) error
	ListAvailableModels(ctx context.Context, forceRefresh bool) ([]ModelInfo, error)
}

// ToolControlPlane abstracts Layer 3 tool listing and runtime toggling.
type ToolControlPlane interface {
	ListToolStatuses() []tools.ToolStatusInfo
	SetToolStatus(toolName string, enabled bool) error
}

// RouterReloader refreshes orchestrator fast-path routing after agent state changes.
type RouterReloader interface {
	ReloadRouter() error
}

// Dependencies supplies runtime control-plane dependencies to config tools.
type Dependencies struct {
	ConfigDir string
	Agents    AgentControlPlane
	Tools     ToolControlPlane
	Router    RouterReloader
}
