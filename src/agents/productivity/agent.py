"""ProductivityAgent implementation."""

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
from src.agents.environment import compose_agent_system_prompt
from src.agents.productivity.prompts import PRODUCTIVITY_AGENT_PROMPT, get_productivity_prompt
from src.agents.productivity.tools import PRODUCTIVITY_TOOLS
from src.models.base import BaseLLMClient


class ProductivityAgent:
    """Specialized worker for Gmail triage, email drafting, and Google Calendar scheduling."""

    def __init__(self, model_client: BaseLLMClient) -> None:
        self.model_client = model_client
        self.agent_type = AgentType.PRODUCTIVITY
        self.system_prompt = get_productivity_prompt()
        self.tools = PRODUCTIVITY_TOOLS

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
        """Runs an autonomous execution turn for the productivity worker."""
        full_system_prompt = compose_agent_system_prompt(
            base_prompt=self.system_prompt,
            agent_name="ProductivityAgent",
            model_client=self.model_client,
            session_id=session_id,
            memory_engine=memory_engine,
            minimal_env=True,
            include_grounding=True,
            include_system_grounding=False,
        )

        ctx = AgentContext(
            session_id=session_id,
            turn_id=turn_id,
            agent_type=self.agent_type,
            user_prompt=prompt,
            system_prompt=full_system_prompt,
            conversation_history=history or [],
            available_tools=self.tools,
            max_iterations=max_iterations,
            attachments=list(attachments) if attachments else [],
        )

        return await run_worker_agent(
            ctx=ctx,
            model_client=self.model_client,
            memory_engine=memory_engine,
            pipe_emitter=pipe_emitter,
            pipe_reader=pipe_reader,
        )
