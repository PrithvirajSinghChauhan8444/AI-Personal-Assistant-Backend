package config

import "assistant/src/tools"

// GetAllConfigTools constructs all self-configuration tools bound to deps.
func GetAllConfigTools(deps Dependencies) []tools.Tool {
	return []tools.Tool{
		NewConfigListAgentsTool(deps),
		NewConfigSetAgentStatusTool(deps),
		NewConfigSetAgentModelTool(deps),
		NewConfigListModelsTool(deps),
		NewConfigListToolsTool(deps),
		NewConfigSetToolStatusTool(deps),
		NewConfigGetSystemTool(deps),
		NewConfigSetSystemTool(deps),
		NewConfigListPersonasTool(deps),
		NewConfigSetPersonaTool(deps),
		NewConfigGetSpeechTool(deps),
		NewConfigSetSpeechTool(deps),
	}
}
