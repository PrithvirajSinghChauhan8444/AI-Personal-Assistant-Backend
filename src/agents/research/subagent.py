"""ResearchSubagent definition for parallel extra_deep swarm execution.

Every subagent in a research swarm is an identical BaseAgent worker whose
assigned goal and bidirectional communication go through SwarmMessageBus.
"""

from __future__ import annotations

import asyncio
from typing import Any, Callable, Dict, List, Optional

from src.agents.Base import BaseAgent
from src.agents.contracts import AgentType, PipeEmitterProtocol, ToolDefinition
from src.agents.engine.tool_dispatcher import ToolDispatcher
from src.agents.research.AgentTools.tools import (
    get_subagent_local_handlers,
    get_subagent_tool_definitions,
)
from src.agents.research.research_modes import ResearchMode, get_mode_config
from src.agents.research.prompts import get_research_prompt
from src.agents.research.swarm_bus import SwarmMessageBus
from src.models.base import BaseLLMClient


class _SubagentProgressEmitter:
    """Forwards subagent thoughts/tool events to the parent turn while suppressing raw tokens."""

    def __init__(self, inner: PipeEmitterProtocol, parent_turn_id: str, worker_id: str) -> None:
        self._inner = inner
        self._parent_turn_id = parent_turn_id
        self._worker_id = worker_id

    async def emit_token(self, turn_id: str, agent_name: str, text_delta: str) -> None:
        return

    async def emit_thought(self, turn_id: str, agent_name: str, thought_delta: str) -> None:
        await self._inner.emit_thought(self._parent_turn_id, f"research:{self._worker_id}", thought_delta)

    async def emit_tool_call(self, turn_id: str, agent_name: str, intent: Any) -> None:
        await self._inner.emit_tool_call(self._parent_turn_id, f"research:{self._worker_id}", intent)

    async def emit_tool_result(self, turn_id: str, agent_name: str, result: Any) -> None:
        await self._inner.emit_tool_result(self._parent_turn_id, f"research:{self._worker_id}", result)

    async def request_hitl(self, turn_id: str, agent_name: str, tool_name: str, args: Dict[str, Any], reason: str) -> bool:
        return await self._inner.request_hitl(self._parent_turn_id, f"research:{self._worker_id}", tool_name, args, reason)


class ResearchSubagent(BaseAgent):
    """Identical swarm worker agent that investigates assigned goals and reports to Lead."""

    include_system_grounding = False
    minimal_runtime_context = True

    def __init__(
        self,
        model_client: BaseLLMClient,
        custom_tools: Optional[List[ToolDefinition]] = None,
        custom_handlers: Optional[Dict[str, Callable[..., Any]]] = None,
        tool_dispatcher: Optional[ToolDispatcher] = None,
        **kwargs: Any,
    ) -> None:
        tools = custom_tools if custom_tools is not None else get_subagent_tool_definitions()
        local_handlers = dict(get_subagent_local_handlers())
        if custom_handlers:
            local_handlers.update(custom_handlers)

        super().__init__(
            model_client=model_client,
            agent_type=AgentType.RESEARCH,
            system_prompt=get_research_prompt(ResearchMode.EXTRA_DEEP),
            tools=tools,
            local_handlers=local_handlers,
            tool_dispatcher=tool_dispatcher,
            **kwargs,
        )

    async def run_swarm_loop(
        self,
        bus: SwarmMessageBus,
        worker_id: str,
        session_id: str,
        parent_turn_id: str,
        initial_goal: str,
        max_iterations: Optional[int] = None,
    ) -> None:
        """Executes assigned goals and polls SwarmMessageBus for follow-up tasks until stopped."""
        mode_cfg = get_mode_config(ResearchMode.EXTRA_DEEP)
        iters = max_iterations or mode_cfg.max_iterations
        progress_emitter = (
            _SubagentProgressEmitter(self._pipe_emitter, parent_turn_id, worker_id)
            if self._pipe_emitter is not None
            else None
        )

        current_goal = initial_goal
        current_instructions = ""
        round_num = 1

        try:
            while not bus.closed:
                turn_id = f"{parent_turn_id}_{worker_id}_r{round_num}"
                reports_before = len(bus.reports)
                prompt = (
                    f"Swarm ID: `{bus.swarm_id}` | Your Worker ID: `{worker_id}` | Round: {round_num}\n"
                    f"Topic: {bus.topic}\n"
                    f"Assigned Goal: {current_goal}\n"
                    + (f"Additional Instructions: {current_instructions}\n" if current_instructions else "")
                    + f"Scratchpad scope_id: `{turn_id}`\n\n"
                    "Investigate your assigned goal thoroughly using primary sources (`net_search`, `net_fetch`). "
                    "When done (or if you need guidance), call `swarm_report_to_lead` with your cited findings "
                    "and open leads, then conclude your response."
                )

                result = await self.execute_turn(
                    session_id=session_id,
                    turn_id=turn_id,
                    prompt=prompt,
                    pipe_emitter=progress_emitter,
                    max_iterations=iters,
                    metadata={
                        "research_mode": ResearchMode.EXTRA_DEEP.value,
                        "max_messages_window": mode_cfg.max_messages_window,
                        "swarm_id": bus.swarm_id,
                        "worker_id": worker_id,
                    },
                )

                # Ensure Lead always receives a report even if the model didn't invoke swarm_report_to_lead
                sent_own_report = any(
                    r.get("worker_id") == worker_id for r in bus.reports[reports_before:]
                )
                if not sent_own_report:
                    await bus.send(
                        sender=worker_id,
                        recipient="lead",
                        kind="report",
                        payload={
                            "goal": current_goal,
                            "round": round_num,
                            "summary": result.final_response,
                            "status": result.status,
                        },
                    )

                if bus.closed:
                    break

                # Wait for next task/reply or stop signal from Lead ResearchAgent
                next_goal = ""
                next_instructions = ""
                should_stop = False
                while not bus.closed:
                    msgs = await bus.poll(worker_id, wait_seconds=15.0, max_messages=5)
                    if not msgs:
                        if bus.closed:
                            should_stop = True
                            break
                        continue
                    for msg in msgs:
                        if msg.kind == "stop":
                            should_stop = True
                            break
                        if msg.kind in ("task", "reply"):
                            next_goal = str(msg.payload.get("goal", "")).strip()
                            next_instructions = str(msg.payload.get("instructions", "")).strip()
                    if should_stop or next_goal:
                        break

                if should_stop or not next_goal:
                    break

                current_goal = next_goal
                current_instructions = next_instructions
                round_num += 1

        except asyncio.CancelledError:
            bus.worker_status[worker_id] = "STOPPED"
            raise
        except Exception as exc:
            bus.worker_status[worker_id] = "ERROR"
            try:
                await bus.send(
                    sender=worker_id,
                    recipient="lead",
                    kind="report",
                    payload={
                        "goal": current_goal,
                        "round": round_num,
                        "summary": f"[Subagent {worker_id} error: {exc}]",
                        "status": "error",
                    },
                )
            except Exception:
                pass
        finally:
            if bus.worker_status.get(worker_id) not in ("ERROR",):
                bus.worker_status[worker_id] = "COMPLETED"
