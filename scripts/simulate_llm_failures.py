"""Simulate Gemini empty/blocked responses, bad tool enums, and silent tool runs."""

from __future__ import annotations

import asyncio
import json
import sys
from pathlib import Path
from types import SimpleNamespace

_PROJECT_ROOT = Path(__file__).resolve().parent.parent
if str(_PROJECT_ROOT) not in sys.path:
    sys.path.insert(0, str(_PROJECT_ROOT))

from src.agents.contracts import AgentContext, AgentType, ToolDefinition, ToolExecutionDomain
from src.agents.engine.react_engine import ReActEngine
from src.agents.engine.tool_dispatcher import ToolDispatcher
from src.models.providers.google import GoogleClient, _sanitize_schema_enums
from src.models.types import ModelEngineError, StreamChunk, ToolCallChunk


class _AsyncChunks:
    def __init__(self, chunks):
        self._chunks = list(chunks)

    def __aiter__(self):
        return self

    async def __anext__(self):
        if not self._chunks:
            raise StopAsyncIteration
        return self._chunks.pop(0)


class _EmptyLLM:
    async def stream_chat(self, messages, system_prompt="", tools=None, **kwargs):
        if False:
            yield StreamChunk()


class _ToolThenSilentLLM:
    def __init__(self) -> None:
        self.calls = 0

    async def stream_chat(self, messages, system_prompt="", tools=None, **kwargs):
        self.calls += 1
        if self.calls == 1:
            yield StreamChunk(
                tool_calls=[
                    ToolCallChunk(
                        call_id="sim_call_1",
                        tool_name="fs_list",
                        arguments_json=json.dumps({"path": "/tmp"}),
                    )
                ]
            )
            return
        if False:
            yield StreamChunk()


async def main() -> None:
    print("=== [1] Simulating Gemini SAFETY-blocked empty stream ===")
    client = GoogleClient(model_name="gemini-primary", api_key="sim-key", fallback_models=[])

    async def fake_blocked_stream(*_args, **_kwargs):
        return _AsyncChunks([
            SimpleNamespace(
                prompt_feedback=SimpleNamespace(block_reason="SAFETY"),
                candidates=[SimpleNamespace(finish_reason="SAFETY", content=SimpleNamespace(parts=[]))],
                usage_metadata=None,
            )
        ])

    client._open_model_stream = fake_blocked_stream  # type: ignore[method-assign]
    try:
        async for _ in client.stream_chat(system_prompt="sys", messages=[{"role": "user", "content": "hi"}]):
            pass
    except ModelEngineError as exc:
        print(f"Caught expected error: {exc}")

    print("\n=== [2] Simulating MALFORMED_FUNCTION_CALL fallback ===")
    fb_client = GoogleClient(model_name="gemini-primary", api_key="sim-key", fallback_models=["gemini-fallback"])

    async def fake_fallback_stream(_types, model_name, *_args):
        if model_name == "gemini-primary":
            return _AsyncChunks([
                SimpleNamespace(
                    prompt_feedback=None,
                    candidates=[SimpleNamespace(finish_reason="MALFORMED_FUNCTION_CALL", content=None)],
                    usage_metadata=None,
                )
            ])
        return _AsyncChunks([
            SimpleNamespace(
                prompt_feedback=None,
                candidates=[
                    SimpleNamespace(
                        finish_reason="STOP",
                        content=SimpleNamespace(parts=[SimpleNamespace(thought=False, text="Fallback succeeded", function_call=None)]),
                    )
                ],
                usage_metadata=None,
            )
        ])

    fb_client._open_model_stream = fake_fallback_stream  # type: ignore[method-assign]
    chunks = [c.text_delta async for c in fb_client.stream_chat(system_prompt="sys", messages=[{"role": "user", "content": "hi"}]) if c.text_delta]
    print(f"Fallback output: {chunks}")

    print("\n=== [3] Simulating empty enum schema sanitization ===")
    bad_schema = {"type": "object", "properties": {"status": {"type": "string", "enum": [""]}}}
    print(f"Sanitized schema: {_sanitize_schema_enums(bad_schema)}")

    print("\n=== [4] Simulating ReActEngine empty 1st turn & tool-then-silent turn ===")
    tool_def = ToolDefinition(
        name="fs_list",
        description="list",
        parameters={"type": "object", "properties": {}},
        execution_domain=ToolExecutionDomain.PYTHON_LOCAL,
    )
    dispatcher = ToolDispatcher(tools=[tool_def], local_handlers={"fs_list": lambda path="": "ok"})

    ctx_empty = AgentContext(
        session_id="sim-py-1",
        turn_id="t1",
        agent_type=AgentType.SYSTEM,
        user_prompt="hi",
        system_prompt="sys",
        available_tools=[tool_def],
        max_iterations=3,
        metadata={"disable_skills": True},
    )
    res_empty = await ReActEngine(model_client=_EmptyLLM(), tool_dispatcher=dispatcher).run(ctx_empty)
    print(f"Empty turn -> status={res_empty.status!r}, response={res_empty.final_response!r}")

    res_tool = await ReActEngine(model_client=_ToolThenSilentLLM(), tool_dispatcher=dispatcher).run(ctx_empty)
    print(f"Tool-then-silent -> status={res_tool.status!r}, response={res_tool.final_response!r}")


if __name__ == "__main__":
    asyncio.run(main())
