"""SystemAgent implementation."""

import subprocess
from typing import Any, Dict, List, Optional

from src.agents.contracts import (
    AgentContext,
    AgentTurnResult,
    AgentType,
    MemoryEngineProtocol,
    PipeEmitterProtocol,
    PipeReaderProtocol,
)
from src.agents.engine.react_engine import run_worker_agent
from src.agents.environment import build_runtime_environment_context
from src.agents.personas import build_persona_prompt_section
from src.agents.system.prompts import get_system_prompt
from src.agents.system.tools import SYSTEM_TOOLS
from src.models.base import BaseLLMClient


class SystemAgent:
    """Specialized worker for Linux OS, shell execution, filesystem, and Git."""

    def __init__(self, model_client: BaseLLMClient) -> None:
        self.model_client = model_client
        self.agent_type = AgentType.SYSTEM
        self.system_prompt = get_system_prompt()
        self.tools = SYSTEM_TOOLS

    async def execute_turn(
        self,
        session_id: str,
        turn_id: str,
        prompt: str,
        history: Optional[List[Dict[str, Any]]] = None,
        pipe_emitter: Optional[PipeEmitterProtocol] = None,
        pipe_reader: Optional[PipeReaderProtocol] = None,
        memory_engine: Optional[MemoryEngineProtocol] = None,
        max_iterations: int = 0,
        attachments: Optional[List[Dict[str, Any]]] = None,
    ) -> AgentTurnResult:
        """Runs an autonomous execution turn for the system worker with request-specific session context."""
        model_name = (
            getattr(self.model_client, "model_name", None)
            or getattr(self.model_client, "model_id", None)
        )
        env_context = build_runtime_environment_context(
            agent_name="SystemAgent",
            model_name=model_name,
            session_id=session_id,
        )
        grounding_context = ""
        active_memory = memory_engine
        if active_memory is None:
            try:
                from src.memory.engine import MemoryEngine
                active_memory = MemoryEngine()
            except Exception:
                active_memory = None

        if active_memory and hasattr(active_memory, "build_grounding_prompt"):
            try:
                grounding_context = active_memory.build_grounding_prompt()
            except Exception:
                grounding_context = ""
        if not grounding_context:
            try:
                from src.memory.vault.vault_manager import VaultManager
                digest = VaultManager().get_compact_grounding_digest()
                if digest:
                    grounding_context = f"=== User Context and Memory Grounding ===\n\n{digest}"
            except Exception:
                grounding_context = ""

        request_context = _build_request_context(history)
        persona_section = build_persona_prompt_section()
        prompt_sections = [self.system_prompt]
        if persona_section:
            prompt_sections.append(persona_section)
        if env_context:
            prompt_sections.append(env_context)
        if grounding_context:
            prompt_sections.append(grounding_context)
        if request_context:
            prompt_sections.append(request_context)
        effective_prompt = "\n\n".join(s for s in prompt_sections if s)

        ctx = AgentContext(
            session_id=session_id,
            turn_id=turn_id,
            agent_type=self.agent_type,
            user_prompt=prompt,
            system_prompt=effective_prompt,
            conversation_history=history or [],
            available_tools=self.tools,
            max_iterations=max_iterations,
            attachments=list(attachments) if attachments else [],
        )

        return await run_worker_agent(
            ctx=ctx,
            model_client=self.model_client,
            memory_engine=active_memory,
            pipe_emitter=pipe_emitter,
            pipe_reader=pipe_reader,
        )


def _get_active_terminal_panes() -> Dict[str, List[str]]:
    """Discovers live pane IDs and foreground commands grouped by tmux session name."""
    panes_by_session: Dict[str, List[str]] = {}
    try:
        res = subprocess.run(
            ["tmux", "list-panes", "-a", "-F", "#{session_name}\t#{pane_id}\t#{pane_current_command}"],
            capture_output=True,
            text=True,
            timeout=2,
        )
        if res.returncode != 0:
            return panes_by_session
        for line in res.stdout.strip().splitlines():
            parts = line.split("\t")
            if len(parts) >= 2 and parts[0].strip() and parts[1].strip():
                sess = parts[0].strip()
                pane_id = parts[1].strip()
                proc = parts[2].strip() if len(parts) > 2 and parts[2].strip() else "shell"
                panes_by_session.setdefault(sess, []).append(f"{pane_id} ({proc})")
    except Exception:
        pass
    return panes_by_session


def _get_active_terminal_sessions() -> List[Dict[str, Any]]:
    """Discovers active persistent terminal sessions directly from tmux."""
    try:
        res = subprocess.run(
            ["tmux", "list-sessions", "-F", "#{session_name}\t#{session_attached}\t#{session_windows}"],
            capture_output=True,
            text=True,
            timeout=2,
        )
        if res.returncode != 0:
            return []

        panes_by_session = _get_active_terminal_panes()
        sessions = []
        for line in res.stdout.strip().splitlines():
            parts = line.split("\t")
            if parts and parts[0].strip():
                name = parts[0].strip()
                sessions.append({
                    "name": name,
                    "attached": len(parts) > 1 and parts[1].strip() == "1",
                    "windows": int(parts[2].strip()) if len(parts) > 2 and parts[2].strip().isdigit() else 1,
                    "panes": panes_by_session.get(name, []),
                })
        return sessions
    except Exception:
        return []


def _get_tmux_config() -> Dict[str, bool]:
    """Reads tmux mode settings from config/system.json with safe headful defaults."""
    try:
        from src.agents.factory import load_system_config
        cfg = load_system_config()
        tmux_cfg = cfg.get("tmux", {}) if isinstance(cfg, dict) else {}
        if isinstance(tmux_cfg, dict):
            return {
                "headless": bool(tmux_cfg.get("headless", False)),
                "managed_by_agent": bool(tmux_cfg.get("managed_by_agent", True)),
            }
    except Exception:
        pass
    return {"headless": False, "managed_by_agent": True}


def _build_tmux_mode_policy() -> str:
    """Formats the configured tmux headless and agent-ownership policy."""
    tmux_cfg = _get_tmux_config()
    if tmux_cfg["headless"]:
        mode_line = (
            "- **Headless Tmux Mode (`tmux.headless: true`)**: Always open and create tmux sessions in "
            "headless/detached mode via `tmux__create-session` (never spawn a visible GUI terminal window "
            "like `kitty`/`alacritty`/`foot` or run `tmux attach` unless the user explicitly asks to open a visible window)."
        )
    else:
        mode_line = (
            "- **Headful Tmux Mode (`tmux.headless: false`)**: ALWAYS use tmux for session management "
            "(never open a bare GUI terminal without tmux). When creating or using a tmux session, always open/attach "
            "it in a visible GUI terminal window (e.g. `<terminal> -e tmux attach -t <session_name>`) unless it is already attached, "
            "and continue managing/executing commands via `tmux__execute-command` and `tmux__capture-pane`."
        )

    owner_line = (
        "- **Agent-Managed Sessions (`tmux.managed_by_agent: true`)**: The agent creates, inspects, and runs commands "
        "in tmux sessions directly via `tmux-mcp` tools (`tmux__create-session`, `tmux__execute-command`, `tmux__capture-pane`)."
        if tmux_cfg["managed_by_agent"]
        else "- **Agent-Managed Sessions (`tmux.managed_by_agent: false`)**: Prefer user-created sessions; only create a session if explicitly requested."
    )
    return f"{mode_line}\n{owner_line}"


def _build_request_context(history: Optional[List[Dict[str, Any]]] = None) -> str:
    """Builds dynamic, authoritative context on live tmux sessions for the current turn.

    Intentionally avoids re-injecting past terminal/session mentions from conversation
    history so closed sessions from earlier turns are never mistaken for running ones.
    """
    sessions = _get_active_terminal_sessions()
    mode_policy = _build_tmux_mode_policy()

    if sessions:
        session_lines = []
        for s in sessions:
            status = "attached to visible desktop window" if s["attached"] else "detached background session"
            win_str = f"{s['windows']} window{'s' if s['windows'] != 1 else ''}"
            panes = s.get("panes") or []
            pane_str = f", panes: {', '.join(panes)}" if panes else ""
            session_lines.append(f"- `{s['name']}` ({status}, {win_str}{pane_str})")
        return (
            "### Live Active Terminal Sessions on Host (Authoritative):\n"
            + "\n".join(session_lines)
            + "\n\n**SESSION SELECTION & REUSE POLICY**:\n"
            "1. **Prefer Available Sessions**: Reuse an existing live session listed above by default. "
            "Do NOT call `tmux__create-session` unless the user explicitly asks for a new/separate session, "
            "or all existing sessions are busy with incompatible foreground processes.\n"
            "2. **Selection Order**: (a) Match the session name if the user specified one; "
            "(b) otherwise prefer an `attached` session over a `detached` one, or the single available session; "
            "(c) inspect `tmux__list-windows` / `tmux__list-panes` / `tmux__capture-pane` to verify an idle pane before running commands.\n"
            "3. **No Stale Assumptions**: Only the sessions listed above are currently running. "
            "Any other session names mentioned in earlier conversation turns are closed/stale—do not target them.\n"
            "4. **No Duplicate Connections**: Never spawn a duplicate interactive/SSH connection via `sys_exec` when an appropriate tmux session is open; use `tmux__execute-command` and `tmux__capture-pane`.\n"
            + mode_policy
        )

    return (
        "### Live Active Terminal Sessions on Host (Authoritative):\n"
        "None (0 active tmux sessions).\n\n"
        "**NO PREVIOUS SESSIONS RUNNING**: Any terminal, SSH, or tmux sessions mentioned in earlier "
        "conversation turns are NO LONGER RUNNING. Do NOT assume a previous session is still active; "
        "use `tmux__create-session` if a persistent terminal session is needed.\n"
        + mode_policy
    )
