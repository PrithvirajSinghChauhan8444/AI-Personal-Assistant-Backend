"""Tool definitions for ConfigAgent."""

from typing import List

from src.agents.contracts import ToolDefinition, ToolExecutionDomain

CONFIG_TOOLS: List[ToolDefinition] = [
    ToolDefinition(
        name="config_list_agents",
        category="config",
        description="Lists all registered assistant agents with their enabled status, assigned model, capabilities, and declared tools.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Call first to verify exact canonical agent IDs and current status.",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="config_set_agent_status",
        category="config",
        description="Enables or disables a specialist worker agent in config/agents.json and reloads routing immediately.",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Protected core agents (manager, config, system) cannot be disabled.",
        parameters={
            "type": "object",
            "properties": {
                "agent_id": {
                    "type": "string",
                    "description": "Canonical agent ID (e.g. curiosity, browser, research, productivity, memory)",
                },
                "enabled": {
                    "type": "boolean",
                    "description": "True to enable the agent, false to disable it",
                },
            },
            "required": ["agent_id", "enabled"],
        },
    ),
    ToolDefinition(
        name="config_set_agent_model",
        category="config",
        description="Updates an agent's assigned LLM model, temperature, or max_iterations in config/agents.json.",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Use config_list_models first if unsure of available model IDs.",
        parameters={
            "type": "object",
            "properties": {
                "agent_id": {
                    "type": "string",
                    "description": "Canonical agent ID (e.g. manager, system, browser, curiosity, config)",
                },
                "model": {
                    "type": "string",
                    "description": "Model identifier (e.g. google:gemini-2.5-flash or gemini-3.5-flash-lite)",
                },
                "temperature": {
                    "type": "number",
                    "description": "Optional sampling temperature between 0.0 and 2.0",
                },
                "max_iterations": {
                    "type": "integer",
                    "description": "Optional max ReAct iterations (>= 0, 0 = unlimited)",
                },
            },
            "required": ["agent_id"],
        },
    ),
    ToolDefinition(
        name="config_list_models",
        category="config",
        description="Lists available LLM models from the model service along with configured default and fallback models from config/system.json.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Use to discover valid model names before calling config_set_agent_model or config_set_system.",
        parameters={
            "type": "object",
            "properties": {
                "force_refresh": {
                    "type": "boolean",
                    "description": "Force refresh model catalog from provider API",
                    "default": False,
                },
            },
        },
    ),
    ToolDefinition(
        name="config_list_tools",
        category="config",
        description="Lists registered Layer 3 tools with their category, risk level, and enabled status.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Use to inspect existing tools and whether a tool is enabled or disabled.",
        parameters={
            "type": "object",
            "properties": {
                "category": {
                    "type": "string",
                    "description": "Optional category filter (e.g. filesystem, system, browser, workspace, config)",
                },
                "status": {
                    "type": "string",
                    "enum": ["all", "enabled", "disabled"],
                    "description": "Filter by enabled status",
                    "default": "all",
                },
            },
        },
    ),
    ToolDefinition(
        name="config_set_tool_status",
        category="config",
        description="Enables or disables a registered Layer 3 tool at runtime and persists the toggle to config/tools.json.",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Self-configuration tools (config_*) cannot be disabled to prevent lockout.",
        parameters={
            "type": "object",
            "properties": {
                "tool_name": {
                    "type": "string",
                    "description": "Exact registered tool name (e.g. sys_exec, browser_navigate)",
                },
                "enabled": {
                    "type": "boolean",
                    "description": "True to enable, false to disable",
                },
            },
            "required": ["tool_name", "enabled"],
        },
    ),
    ToolDefinition(
        name="config_get_system",
        category="config",
        description="Reads the assistant's current runtime configuration from config/system.json.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Use before modifying system settings to verify current values.",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="config_set_system",
        category="config",
        description="Safely updates allowlisted runtime settings in config/system.json (timezone, log_level, max_turn_iterations, artifact_spillover_threshold_bytes, memory_similarity_threshold, enable_mail_watcher, default_model, active_model, auto_fallback_on_quota, tmux_headless).",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Always inspect config_get_system first, and inform the user that system.json changes require restarting the assistant.",
        parameters={
            "type": "object",
            "properties": {
                "timezone": {"type": "string", "description": "IANA timezone (e.g. Asia/Kolkata, UTC)"},
                "log_level": {"type": "string", "enum": ["DEBUG", "INFO", "WARN", "ERROR"]},
                "max_turn_iterations": {"type": "integer", "description": "Default max iterations (>= 0, 0 = unlimited)"},
                "artifact_spillover_threshold_bytes": {"type": "integer", "description": "Minimum 1024 bytes"},
                "memory_similarity_threshold": {"type": "number", "description": "Between 0.0 and 1.0"},
                "enable_mail_watcher": {"type": "boolean"},
                "default_model": {"type": "string", "description": "Updates models.default_model"},
                "active_model": {"type": "string", "description": "Updates models.active_model"},
                "auto_fallback_on_quota": {"type": "boolean", "description": "Updates models.auto_fallback_on_quota"},
                "tmux_headless": {"type": "boolean", "description": "Updates tmux.headless"},
            },
        },
    ),
    ToolDefinition(
        name="config_list_personas",
        category="config",
        description="Lists all available assistant personas from config/personas/ and shows which persona is active.",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Use to discover valid persona IDs and check which persona is currently active.",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="config_set_persona",
        category="config",
        description="Switches the active assistant persona mid-chat in config/system.json (applies immediately on the next turn without restarting).",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Use config_list_personas first if unsure of available persona IDs. Takes effect immediately on the next turn.",
        parameters={
            "type": "object",
            "properties": {
                "persona_id": {
                    "type": "string",
                    "description": "Persona identifier matching a file in config/personas/ (e.g. current, buddy, companion)",
                },
            },
            "required": ["persona_id"],
        },
    ),
    ToolDefinition(
        name="config_get_speech",
        category="config",
        description="Reads the assistant's neural TTS configuration from config/speech.json (engine, speed, voices, sample_rate_hz, speaker_id).",
        risk="LOW",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Use before modifying speech settings to verify active engine and voice values.",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="config_set_speech",
        category="config",
        description="Safely updates neural TTS settings in config/speech.json (engine, speed, voice_kokoro, voice_piper, voice_piper_hi, voice_piper_en, sample_rate_hz, speaker_id). Takes effect immediately.",
        risk="MEDIUM",
        execution_domain=ToolExecutionDomain.GO_NATIVE,
        required_capability="config",
        prompt_usage_tip="Use config_get_speech first to inspect current values. Changes apply immediately on the next speech synthesis without restart.",
        parameters={
            "type": "object",
            "properties": {
                "engine": {"type": "string", "enum": ["kokoro", "piper"], "description": "Primary local TTS engine"},
                "speed": {"type": "number", "description": "Playback speed multiplier between 0.5 and 2.0"},
                "voice_kokoro": {"type": "string", "description": "Kokoro voice preset (e.g. am_michael, af_bella)"},
                "voice_piper": {"type": "string", "description": "Default Piper ONNX voice filename"},
                "voice_piper_hi": {"type": "string", "description": "Piper ONNX voice filename for Hindi text"},
                "voice_piper_en": {"type": "string", "description": "Piper ONNX voice filename for English text"},
                "sample_rate_hz": {"type": "integer", "description": "Sample rate in Hz (e.g. 24000 for Kokoro, 22050 for Piper)"},
                "speaker_id": {"type": "integer", "description": "Optional multi-speaker Piper ID (>= 0)"},
                "clear_speaker_id": {"type": "boolean", "description": "Set true to reset speaker_id to null"},
            },
        },
    ),
]
