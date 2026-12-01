"""CuriosityAgent implementation for System Discovery, Audit, and Calibration."""

from __future__ import annotations

import sys
from typing import Any, Dict, List, Optional
import uuid

from src.agents.Base import BaseAgent
from src.agents.contracts import (
    AgentContext,
    AgentTurnResult,
    AgentType,
    MemoryEngineProtocol,
    PipeEmitterProtocol,
    PipeReaderProtocol,
    ToolDefinition,
)
from src.agents.curiosity.prompts import get_curiosity_prompt
from src.agents.curiosity.tools import CURIOSITY_TOOLS, get_curiosity_local_handlers
from src.agents.engine.tool_dispatcher import ToolDispatcher
from src.models.base import BaseLLMClient


class CuriosityAgent(BaseAgent):
    """Specialist worker for read-only system audit, directory/binding mapping, and user calibration."""

    def __init__(
        self,
        model_client: BaseLLMClient,
        memory_engine: Optional[MemoryEngineProtocol] = None,
        custom_tools: Optional[List[ToolDefinition]] = None,
        tool_dispatcher: Optional[ToolDispatcher] = None,
        **kwargs: Any,
    ) -> None:
        tools = custom_tools if custom_tools is not None else list(CURIOSITY_TOOLS)
        local_handlers = get_curiosity_local_handlers()

        super().__init__(
            model_client=model_client,
            agent_type=AgentType.CURIOSITY,
            system_prompt=get_curiosity_prompt(),
            tools=tools,
            memory_engine=memory_engine,
            local_handlers=local_handlers,
            tool_dispatcher=tool_dispatcher,
            **kwargs,
        )

    def create_context(
        self,
        session_id: str,
        turn_id: str,
        prompt: str,
        history: Optional[List[Dict[str, Any]]] = None,
        max_iterations: Optional[int] = None,
        metadata: Optional[Dict[str, Any]] = None,
        attachments: Optional[List[Dict[str, Any]]] = None,
    ) -> AgentContext:
        ctx = super().create_context(
            session_id=session_id,
            turn_id=turn_id,
            prompt=prompt,
            history=history,
            max_iterations=max_iterations,
            metadata=metadata,
            attachments=attachments,
        )
        # Ensure current vault grounding is visible if memory_engine wasn't attached on __init__
        if "=== User Context and Memory Grounding ===" not in ctx.system_prompt:
            active_memory = self._memory_engine
            if active_memory is None:
                try:
                    from src.memory.engine import MemoryEngine
                    active_memory = MemoryEngine()
                    self._memory_engine = active_memory
                    if self.tool_dispatcher:
                        self.tool_dispatcher.python_executor.memory_engine = active_memory
                except Exception:
                    active_memory = None
            if active_memory and hasattr(active_memory, "build_grounding_prompt"):
                grounding = active_memory.build_grounding_prompt()
                if grounding:
                    ctx.system_prompt = f"{ctx.system_prompt}\n\n{grounding}".strip()
        return ctx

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
        if memory_engine is not None and self._memory_engine is None:
            self._memory_engine = memory_engine
            if self.tool_dispatcher:
                self.tool_dispatcher.python_executor.memory_engine = memory_engine
        return await super().execute_turn(
            session_id=session_id,
            turn_id=turn_id,
            prompt=prompt,
            history=history,
            pipe_emitter=pipe_emitter,
            pipe_reader=pipe_reader,
            memory_engine=memory_engine or self._memory_engine,
            max_iterations=max_iterations,
            metadata=metadata,
            tool_dispatcher=tool_dispatcher,
            attachments=attachments,
        )

    async def run_standalone(
        self,
        prompt: str,
        history: Optional[List[Dict[str, Any]]] = None,
        verbose: bool = True,
        max_iterations: int = 0,
    ) -> AgentTurnResult:
        """Executes a standalone curiosity/audit turn directly in terminal."""
        from src.agents.memory.__main__ import StandaloneConsoleEmitter

        session_id = f"curiosity_{uuid.uuid4().hex[:8]}"
        turn_id = f"turn_{uuid.uuid4().hex[:8]}"
        emitter = StandaloneConsoleEmitter(verbose=verbose)

        result = await self.execute_turn(
            session_id=session_id,
            turn_id=turn_id,
            prompt=prompt,
            history=history,
            pipe_emitter=emitter,
            pipe_reader=emitter,
            max_iterations=max_iterations,
        )

        if not emitter.has_streamed_tokens and result.final_response:
            sys.stdout.write(f"{result.final_response}\n")
            sys.stdout.flush()
        else:
            emitter.flush()

        return result
