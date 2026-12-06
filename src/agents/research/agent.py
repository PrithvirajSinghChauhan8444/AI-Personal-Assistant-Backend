"""ResearchAgent implementation using the standard BaseAgent architecture.

Provides the specialized worker for multi-tier research across four modes:
- ``quick``: Fast single-query lookup (auto-detected)
- ``standard``: Balanced multi-source verification (auto-detected)
- ``deep``: Iterative multi-hop research with scratchpad & saved report (auto-detected)
- ``extra_deep``: Parallel ResearchSubagent swarm coordinated via message-queue API tools
"""

from __future__ import annotations

import asyncio
from typing import Any, Callable, Dict, List, Optional

from src.agents.Base import BaseAgent
from src.agents.contracts import (
    AgentTurnResult,
    AgentType,
    MemoryEngineProtocol,
    PipeEmitterProtocol,
    PipeReaderProtocol,
    ToolDefinition,
)
from src.agents.engine.tool_dispatcher import ToolDispatcher
from src.agents.research.AgentTools import (
    get_research_local_handlers,
    get_research_tool_definitions,
)
from src.agents.research.research_modes import (
    DEFAULT_EXTRA_DEEP_AGENTS,
    DEFAULT_EXTRA_DEEP_TIME_MINUTES,
    MAX_EXTRA_DEEP_AGENTS,
    MAX_EXTRA_DEEP_TIME_MINUTES,
    MIN_EXTRA_DEEP_AGENTS,
    MIN_EXTRA_DEEP_TIME_MINUTES,
    ResearchMode,
    get_mode_config,
    resolve_research_mode,
)
from src.agents.research.prompts import get_research_lead_prompt, get_research_prompt
from src.agents.research.subagent import ResearchSubagent
from src.agents.research.swarm_bus import (
    SwarmMessageBus,
    SwarmRegistry,
    reset_swarm_launcher,
    reset_swarm_registry,
    set_swarm_launcher,
    set_swarm_registry,
)
from src.models.base import BaseLLMClient


class ResearchAgent(BaseAgent):
    """Specialized worker for quick, standard, deep, and extra_deep research."""

    include_system_grounding = False
    minimal_runtime_context = True

    def __init__(
        self,
        model_client: BaseLLMClient,
        custom_tools: Optional[List[ToolDefinition]] = None,
        custom_handlers: Optional[Dict[str, Callable]] = None,
        tool_dispatcher: Optional[ToolDispatcher] = None,
        **kwargs: Any,
    ) -> None:
        tools = custom_tools if custom_tools is not None else get_research_tool_definitions()
        local_handlers = dict(get_research_local_handlers())
        if custom_handlers:
            local_handlers.update(custom_handlers)

        self._custom_tools = custom_tools
        self._custom_handlers = custom_handlers
        self._swarm_registry = SwarmRegistry()

        super().__init__(
            model_client=model_client,
            agent_type=AgentType.RESEARCH,
            system_prompt=get_research_prompt(ResearchMode.STANDARD),
            tools=tools,
            local_handlers=local_handlers,
            tool_dispatcher=tool_dispatcher,
            **kwargs,
        )

    def _build_swarm_launcher(
        self,
        session_id: str,
        parent_turn_id: str,
        pipe_emitter: Optional[PipeEmitterProtocol] = None,
        pipe_reader: Optional[PipeReaderProtocol] = None,
        memory_engine: Optional[MemoryEngineProtocol] = None,
        tool_dispatcher: Optional[ToolDispatcher] = None,
    ) -> Callable[[SwarmMessageBus, str, str, str], asyncio.Task[Any]]:
        """Creates a launcher callable used by swarm_init_agents to spawn identical ResearchSubagents."""

        def _launch(bus: SwarmMessageBus, worker_id: str, topic: str, initial_goal: str) -> asyncio.Task[Any]:
            subagent = ResearchSubagent(
                model_client=self._model_client,
                tool_dispatcher=tool_dispatcher or getattr(self, "tool_dispatcher", None),
                pipe_emitter=pipe_emitter or self._pipe_emitter,
                pipe_reader=pipe_reader or self._pipe_reader,
                memory_engine=memory_engine or self._memory_engine,
            )
            return asyncio.create_task(
                subagent.run_swarm_loop(
                    bus=bus,
                    worker_id=worker_id,
                    session_id=session_id,
                    parent_turn_id=parent_turn_id,
                    initial_goal=initial_goal,
                ),
                name=f"swarm_{bus.swarm_id}_{worker_id}",
            )

        return _launch

    async def execute_turn(
        self,
        session_id: str,
        turn_id: str,
        prompt: str,
        history: Optional[List[Dict[str, Any]]] = None,
        pipe_emitter: Optional[PipeEmitterProtocol] = None,
        pipe_reader: Optional[PipeReaderProtocol] = None,
        memory_engine: Optional[MemoryEngineProtocol] = None,
        max_iterations: Optional[int] = None,
        metadata: Optional[Dict[str, Any]] = None,
        tool_dispatcher: Optional[ToolDispatcher] = None,
        attachments: Optional[List[Dict[str, Any]]] = None,
    ) -> AgentTurnResult:
        """Executes a research turn, dispatching by resolved ResearchMode."""
        mode, cleaned_prompt, extra_params = resolve_research_mode(prompt, metadata)
        mode_cfg = get_mode_config(mode)
        effective_metadata = dict(metadata or {})
        effective_metadata["research_mode"] = mode.value
        effective_metadata.setdefault("max_messages_window", mode_cfg.max_messages_window)

        if mode == ResearchMode.EXTRA_DEEP:
            active_emitter = pipe_emitter or self._pipe_emitter
            if not cleaned_prompt:
                msg = (
                    "Please provide a research topic along with `/extra-deep`.\n"
                    "Example: `/extra-deep --agents 3 --time 5 Impact of solid-state batteries on EVs`"
                )
                if active_emitter is not None:
                    try:
                        await active_emitter.emit_token(turn_id, "research", msg)
                    except Exception:
                        pass
                return AgentTurnResult(
                    status="waiting_for_user_confirmation",
                    final_response=msg,
                    iterations_used=0,
                    tool_calls_executed=0,
                )

            if not extra_params.has_explicit_params:
                msg = (
                    f"**Extra-Deep Research Swarm** requested for: *{cleaned_prompt}*\n\n"
                    "Before spawning parallel research agents, please confirm:\n"
                    f"1. **Number of research agents/lenses**: `{MIN_EXTRA_DEEP_AGENTS}–{MAX_EXTRA_DEEP_AGENTS}` "
                    f"(default: `{DEFAULT_EXTRA_DEEP_AGENTS}`)\n"
                    f"2. **Time budget (minutes)**: `{MIN_EXTRA_DEEP_TIME_MINUTES}–{MAX_EXTRA_DEEP_TIME_MINUTES}` "
                    f"(default: `{DEFAULT_EXTRA_DEEP_TIME_MINUTES}`)\n"
                    "3. **Specific focus lenses** *(optional — otherwise auto-planned)*\n\n"
                    f"To launch immediately, run:\n"
                    f"`/extra-deep --agents {DEFAULT_EXTRA_DEEP_AGENTS} --time {DEFAULT_EXTRA_DEEP_TIME_MINUTES} {cleaned_prompt}`"
                )
                if active_emitter is not None:
                    try:
                        await active_emitter.emit_token(turn_id, "research", msg)
                    except Exception:
                        pass
                return AgentTurnResult(
                    status="waiting_for_user_confirmation",
                    final_response=msg,
                    iterations_used=0,
                    tool_calls_executed=0,
                )

            self.system_prompt = get_research_lead_prompt()
            lenses_note = (
                f"\nRequested initial lenses: {', '.join(extra_params.lenses)}"
                if extra_params.lenses
                else ""
            )
            effective_prompt = (
                f"Extra-Deep Research Topic: {cleaned_prompt}\n"
                f"Swarm Parameters: num_agents={extra_params.num_agents}, "
                f"min_time_minutes={extra_params.time_budget_minutes}"
                f"{lenses_note}\n\n"
                "Start by calling `swarm_init_agents`, then manage the swarm with "
                "`swarm_poll_reports` and `swarm_send_task` until `min_time_reached` is true, "
                "call `swarm_shutdown`, save the final report with `research_save_report`, "
                "and present the synthesized report."
            )
            effective_max_iters = (
                max_iterations
                if max_iterations is not None
                else max(40, extra_params.time_budget_minutes * 8)
            )
            launcher = self._build_swarm_launcher(
                session_id=session_id,
                parent_turn_id=turn_id,
                pipe_emitter=pipe_emitter,
                pipe_reader=pipe_reader,
                memory_engine=memory_engine,
                tool_dispatcher=tool_dispatcher,
            )
            reg_token = set_swarm_registry(self._swarm_registry)
            token = set_swarm_launcher(launcher)
            try:
                return await super().execute_turn(
                    session_id=session_id,
                    turn_id=turn_id,
                    prompt=effective_prompt,
                    history=history,
                    pipe_emitter=pipe_emitter,
                    pipe_reader=pipe_reader,
                    memory_engine=memory_engine,
                    max_iterations=effective_max_iters,
                    metadata=effective_metadata,
                    tool_dispatcher=tool_dispatcher,
                    attachments=attachments,
                )
            finally:
                reset_swarm_launcher(token)
                reset_swarm_registry(reg_token)

        self.system_prompt = get_research_prompt(mode)
        effective_max_iters = (
            max_iterations
            if max_iterations is not None
            else (self._max_iterations if self._max_iterations > 0 else mode_cfg.max_iterations)
        )
        effective_prompt = cleaned_prompt or prompt
        if mode == ResearchMode.DEEP:
            effective_prompt = f"{effective_prompt}\n\n[Scratchpad scope_id: {turn_id}]"

        return await super().execute_turn(
            session_id=session_id,
            turn_id=turn_id,
            prompt=effective_prompt,
            history=history,
            pipe_emitter=pipe_emitter,
            pipe_reader=pipe_reader,
            memory_engine=memory_engine,
            max_iterations=effective_max_iters,
            metadata=effective_metadata,
            tool_dispatcher=tool_dispatcher,
            attachments=attachments,
        )
