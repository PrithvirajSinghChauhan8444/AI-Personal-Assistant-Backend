"""Iteration resolution and non-aborting loop/failure guardrails for ReActEngine."""

from __future__ import annotations

import json
from typing import Any, Dict, Optional

from src.agents.contracts import DEFAULT_MAX_ITERATIONS, ToolCallResult

REPEAT_CALL_NOTICE_THRESHOLD = 3
CONSTANT_FAILURE_NOTICE_THRESHOLD = 3
POLLING_TOOL_NAMES = frozenset({"swarm_poll_reports", "tmux__capture-pane"})

_ERROR_OUTPUT_PREFIXES = (
    "Error:",
    "error:",
    "Python execution error",
    "Memory tool error",
    "Go error:",
    "Go subprocess error",
)


def resolve_max_iterations(
    explicit_max: Optional[int] = None,
    configured_max: Optional[int] = None,
) -> int:
    """Resolves effective iteration cap from explicit override, agent config, system config, or default."""
    if explicit_max is not None and explicit_max > 0:
        return int(explicit_max)
    if configured_max is not None and configured_max > 0:
        return int(configured_max)
    try:
        from src.agents.factory import load_system_config

        sys_cfg = load_system_config()
        raw_sys = sys_cfg.get("max_turn_iterations")
        if isinstance(raw_sys, int) and raw_sys > 0:
            return raw_sys
    except Exception:
        pass
    return DEFAULT_MAX_ITERATIONS


def build_call_signature(tool_name: str, arguments: Any) -> str:
    """Builds a deterministic canonical signature for a tool invocation."""
    try:
        args_json = json.dumps(arguments or {}, sort_keys=True, default=str)
    except Exception:
        args_json = str(arguments)
    return f"{tool_name}:{args_json}"


def is_tool_failure(result: ToolCallResult) -> bool:
    """Determines whether a ToolCallResult represents an execution failure."""
    if result.is_error:
        return True
    stripped = (result.output or "").lstrip()
    if not stripped:
        return False
    if stripped.startswith(_ERROR_OUTPUT_PREFIXES):
        return True
    if stripped.startswith("{"):
        try:
            parsed = json.loads(stripped)
            if isinstance(parsed, dict):
                if parsed.get("status") == "error" or bool(parsed.get("error")):
                    return True
        except Exception:
            pass
    return False


class LoopFailureTracker:
    """Tracks repeated tool calls and constant failures, emitting steering prompts instead of aborting."""

    def __init__(
        self,
        repeat_threshold: int = REPEAT_CALL_NOTICE_THRESHOLD,
        failure_threshold: int = CONSTANT_FAILURE_NOTICE_THRESHOLD,
    ) -> None:
        self.repeat_threshold = max(2, repeat_threshold)
        self.failure_threshold = max(2, failure_threshold)
        self._identical_call_counts: Dict[str, int] = {}
        self._identical_failure_counts: Dict[str, int] = {}
        self._tool_consecutive_failures: Dict[str, int] = {}
        self._total_consecutive_failures: int = 0

    def record_and_advise(
        self, tool_name: str, arguments: Any, result: ToolCallResult
    ) -> Optional[str]:
        """Records a tool outcome and returns an agent-facing prompt if stuck in failure or repetition."""
        sig = build_call_signature(tool_name, arguments)
        self._identical_call_counts[sig] = self._identical_call_counts.get(sig, 0) + 1
        call_count = self._identical_call_counts[sig]

        if is_tool_failure(result):
            self._identical_failure_counts[sig] = self._identical_failure_counts.get(sig, 0) + 1
            self._tool_consecutive_failures[tool_name] = (
                self._tool_consecutive_failures.get(tool_name, 0) + 1
            )
            self._total_consecutive_failures += 1

            fail_streak = max(
                self._identical_failure_counts[sig],
                self._tool_consecutive_failures[tool_name],
                self._total_consecutive_failures,
            )
            if fail_streak >= self.failure_threshold:
                return (
                    f"[CONSTANT FAILURE DETECTED] Tool '{tool_name}' has failed repeatedly "
                    f"({fail_streak} consecutive failures). Do NOT keep retrying the same failing action. "
                    "Try a different approach or alternative tool, or stop calling tools and inform the user "
                    "clearly about what failed and why."
                )
            return None

        self._identical_failure_counts[sig] = 0
        self._tool_consecutive_failures[tool_name] = 0
        self._total_consecutive_failures = 0

        if tool_name not in POLLING_TOOL_NAMES and call_count >= self.repeat_threshold:
            return (
                f"[REPEATED CALL DETECTED] You have called '{tool_name}' with identical arguments "
                f"{call_count} times in this turn. Do NOT repeat the exact same call again. "
                "Use the results you already observed, try a different approach, or respond to the user now."
            )
        return None
