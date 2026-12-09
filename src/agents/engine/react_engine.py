"""Framework-Free Async ReAct Engine for Layer 6 Agents."""

import asyncio
import dataclasses
import json
import time
import uuid
from typing import Any, Dict, List, Optional

from src.agents.contracts import (
    DEFAULT_MAX_ITERATIONS,
    AgentContext,
    AgentTurnResult,
    MemoryEngineProtocol,
    PipeEmitterProtocol,
    PipeReaderProtocol,
    ReActObserver,
    ToolCallIntent,
    ToolCallResult,
    ToolExecutionDomain,
    WorkerExecutionSnapshot,
)
from src.agents.engine.loop_guard import LoopFailureTracker, resolve_max_iterations
from src.agents.engine.tool_dispatcher import ToolDispatcher
from src.models.base import BaseLLMClient
from src.models.types import ToolCallChunk

_active_workers: Dict[str, Dict[str, Any]] = {}
_global_observers: List[ReActObserver] = []

WORKER_SCOPE_RULE = (
    "### Worker Scope Rule\n"
    "- Focus strictly on your assigned subtask and only perform actions supported by your available tools.\n"
    "- Ignore any part of the `Original User Request` that is outside your capabilities or assigned to another worker—do not attempt it, mention it, or apologize for lacking tools for it.\n"
    "- Only if your assigned subtask itself cannot be completed with your available tools, state that concisely."
)


def register_global_react_observer(observer: ReActObserver) -> None:
    """Registers a process-wide observer for ReAct lifecycle events."""
    if observer not in _global_observers:
        _global_observers.append(observer)


def unregister_global_react_observer(observer: ReActObserver) -> None:
    """Unregisters a process-wide ReAct observer."""
    if observer in _global_observers:
        _global_observers.remove(observer)


def get_worker_snapshot(worker_id: str) -> WorkerExecutionSnapshot:
    """Returns the live execution snapshot for a specialist worker."""
    clean_id = worker_id.strip().lower()
    entry = _active_workers.get(clean_id)
    if not entry:
        return WorkerExecutionSnapshot(
            worker_id=clean_id,
            turn_id="",
            is_running=False,
            current_iteration=0,
            max_iterations=0,
            active_tool=None,
            elapsed_ms=0,
            total_tool_calls=0,
            tokens_streamed=0,
        )

    start_time = entry.get("start_time")
    elapsed_ms = int((time.perf_counter() - start_time) * 1000) if start_time else 0

    return WorkerExecutionSnapshot(
        worker_id=clean_id,
        turn_id=entry.get("turn_id", ""),
        is_running=entry.get("is_running", False),
        current_iteration=entry.get("current_iteration", 0),
        max_iterations=entry.get("max_iterations", DEFAULT_MAX_ITERATIONS),
        active_tool=entry.get("active_tool"),
        elapsed_ms=elapsed_ms,
        total_tool_calls=entry.get("total_tool_calls", 0),
        tokens_streamed=entry.get("tokens_streamed", 0),
    )


class ReActEngine:
    """Orchestrates an asynchronous ReAct loop with strict iteration guardrails."""

    def __init__(
        self,
        model_client: BaseLLMClient,
        memory_engine: Optional[MemoryEngineProtocol] = None,
        pipe_emitter: Optional[PipeEmitterProtocol] = None,
        pipe_reader: Optional[PipeReaderProtocol] = None,
        tool_dispatcher: Optional[ToolDispatcher] = None,
    ) -> None:
        self.model_client = model_client
        self.memory_engine = memory_engine
        self.pipe_emitter = pipe_emitter
        self.pipe_reader = pipe_reader
        self.tool_dispatcher = tool_dispatcher or ToolDispatcher(
            pipe_emitter=pipe_emitter,
            pipe_reader=pipe_reader,
            memory_engine=memory_engine,
        )
        self._observers: List[ReActObserver] = []

    def register_react_observer(self, observer: ReActObserver) -> None:
        """Registers an observer for this engine instance."""
        if observer not in self._observers:
            self._observers.append(observer)

    def unregister_react_observer(self, observer: ReActObserver) -> None:
        """Unregisters an observer from this engine instance."""
        if observer in self._observers:
            self._observers.remove(observer)

    def _get_observers(self) -> List[ReActObserver]:
        return list(dict.fromkeys(self._observers + _global_observers))

    def _prepare_skills(
        self,
        ctx: AgentContext,
        worker_id: str,
    ) -> tuple[AgentContext, List[Any], List[str]]:
        """Injects progressive-disclosure skill index, preloaded skills, and skill tools."""
        effective_tools = list(ctx.available_tools) if ctx.available_tools else []
        if worker_id == "summarizer" or (ctx.metadata and ctx.metadata.get("disable_skills")):
            return ctx, effective_tools, []

        try:
            from src.skills import build_skill_index_prompt, get_skill_loader

            loader = get_skill_loader()
            prompt_additions, preloaded_names = self._inject_preloaded_skills(ctx, loader)
            if loader.list_skills(agent_name=worker_id) and loader.config.get("inject_into_workers", True):
                if "### Available Skills" not in (ctx.system_prompt or ""):
                    idx_prompt = build_skill_index_prompt(agent_name=worker_id)
                    if idx_prompt:
                        prompt_additions.append(idx_prompt)
                self._attach_skill_tools(ctx, effective_tools)

            if prompt_additions:
                base = (ctx.system_prompt or "").strip()
                merged = f"{base}\n\n" + "\n\n".join(prompt_additions) if base else "\n\n".join(prompt_additions)
                ctx = dataclasses.replace(ctx, system_prompt=merged)
            return ctx, effective_tools, preloaded_names
        except Exception as err:
            import sys
            sys.stderr.write(f"[ReActEngine] Warning: skill setup failed for {worker_id}: {err}\n")
            return ctx, effective_tools, []

    @staticmethod
    def _inject_preloaded_skills(ctx: AgentContext, loader: Any) -> tuple[List[str], List[str]]:
        """Formats explicitly requested skills from ctx.metadata into prompt additions."""
        from src.skills import build_preloaded_skills_prompt

        raw = ctx.metadata.get("skills") if ctx.metadata else None
        if isinstance(raw, str):
            raw = [s.strip() for s in raw.split(",") if s.strip()]
        if not isinstance(raw, (list, tuple)) or not raw:
            return [], []

        preloaded = build_preloaded_skills_prompt(raw)
        if not preloaded:
            return [], []

        names: List[str] = []
        for item in raw:
            clean = str(item).strip().lower()
            if clean and loader.get_metadata(clean) and clean not in names:
                names.append(clean)
        return [preloaded], names

    def _attach_skill_tools(self, ctx: AgentContext, effective_tools: List[Any]) -> None:
        """Registers skill_list and skill_load on the worker's tool list and dispatcher."""
        if not effective_tools and not (ctx.metadata and ctx.metadata.get("enable_skills")):
            return
        from src.skills import SKILL_LOCAL_HANDLERS, SKILL_TOOLS

        existing_names = {t.name for t in effective_tools}
        for tool_def in SKILL_TOOLS:
            if tool_def.name not in existing_names:
                effective_tools.append(tool_def)
                self.tool_dispatcher.register_tool_definition(tool_def)
        for h_name, h_fn in SKILL_LOCAL_HANDLERS.items():
            if h_name not in self.tool_dispatcher.local_handlers:
                self.tool_dispatcher.register_handler(h_name, h_fn)

    @staticmethod
    def _apply_worker_scope_rule(ctx: AgentContext, worker_id: str) -> AgentContext:
        """Ensures specialist workers stay scoped to their assigned subtask and tools."""
        if worker_id == "summarizer":
            return ctx
        base = (ctx.system_prompt or "").strip()
        if "### Worker Scope Rule" in base:
            return ctx
        merged = f"{base}\n\n{WORKER_SCOPE_RULE}" if base else WORKER_SCOPE_RULE
        return dataclasses.replace(ctx, system_prompt=merged)

    async def run(self, ctx: AgentContext) -> AgentTurnResult:
        """Executes the autonomous reasoning and action loop for a given context."""
        worker_id = (ctx.agent_type.value if hasattr(ctx.agent_type, "value") else str(ctx.agent_type)).lower()
        ctx = self._apply_worker_scope_rule(ctx, worker_id)
        ctx, effective_tools, skills_used = self._prepare_skills(ctx, worker_id)
        if skills_used and hasattr(self.pipe_emitter, "emit_thought"):
            try:
                await self.pipe_emitter.emit_thought(
                    ctx.turn_id,
                    worker_id,
                    f"[Skills] Preloaded: {', '.join(skills_used)}",
                )
            except Exception:
                pass
        effective_max_iterations = resolve_max_iterations(ctx.max_iterations)
        _active_workers[worker_id] = {
            "turn_id": ctx.turn_id,
            "is_running": True,
            "start_time": time.perf_counter(),
            "current_iteration": 0,
            "max_iterations": effective_max_iterations,
            "active_tool": None,
            "total_tool_calls": 0,
            "tokens_streamed": 0,
        }

        messages = _build_initial_messages(
            ctx.conversation_history,
            ctx.user_prompt,
            attachments=ctx.attachments,
        )

        tool_schemas = [t.to_dict() for t in effective_tools] if effective_tools else None
        tracker = LoopFailureTracker()
        iterations = 0
        total_tool_calls = 0
        executed_tools: List[str] = []
        latest_text = ""

        try:
            while iterations < effective_max_iterations:
                iterations += 1
                if worker_id in _active_workers:
                    _active_workers[worker_id]["current_iteration"] = iterations

                # 2C: Turn-aligned sliding-window context guardrail to prevent overflow without orphaning tool results
                raw_window = ctx.metadata.get("max_messages_window", 20) if isinstance(ctx.metadata, dict) else 20
                try:
                    window_limit = max(6, int(raw_window))
                except (TypeError, ValueError):
                    window_limit = 20
                if len(messages) > window_limit:
                    messages = _trim_messages_to_window(messages, max_messages=window_limit)

                step_text, tool_chunks = await self._stream_model_turn(ctx, messages, tool_schemas)
                if step_text:
                    latest_text = step_text

                if not tool_chunks:
                    for obs in self._get_observers():
                        try:
                            obs.on_iteration_end(worker_id, ctx.turn_id, iterations)
                        except Exception:
                            pass

                    if not latest_text.strip():
                        if executed_tools:
                            summary = f"Completed tool execution ({', '.join(dict.fromkeys(executed_tools))})."
                            return AgentTurnResult(
                                status="success",
                                final_response=summary,
                                iterations_used=iterations,
                                tool_calls_executed=total_tool_calls,
                                skills_used=skills_used,
                            )
                        return AgentTurnResult(
                            status="error",
                            final_response="Execution error: model returned an empty response with no text or tool calls.",
                            iterations_used=iterations,
                            tool_calls_executed=total_tool_calls,
                            skills_used=skills_used,
                        )

                    return AgentTurnResult(
                        status="success",
                        final_response=latest_text,
                        iterations_used=iterations,
                        tool_calls_executed=total_tool_calls,
                        skills_used=skills_used,
                    )

                tool_intents = self._parse_tool_intents(tool_chunks)
                total_tool_calls += len(tool_intents)
                executed_tools.extend(i.tool_name for i in tool_intents if i.tool_name)

                self._record_assistant_turn(messages, step_text, tool_intents)
                challenge = await self._execute_and_record_tools(
                    ctx, messages, tool_intents, skills_used=skills_used, tracker=tracker
                )

                # 2A: Human-in-the-Loop (HITL) Termination Guardrail
                if challenge:
                    return AgentTurnResult(
                        status="waiting_for_user_confirmation",
                        final_response=(
                            f"Action requires user confirmation: {challenge.get('command', 'destructive command')}\n"
                            f"Reason: {challenge.get('reason', 'Potentially destructive operation')}\n"
                            f"Please confirm to proceed."
                        ),
                        iterations_used=iterations,
                        tool_calls_executed=total_tool_calls,
                        skills_used=skills_used,
                    )

                for obs in self._get_observers():
                    try:
                        obs.on_iteration_end(worker_id, ctx.turn_id, iterations)
                    except Exception:
                        pass

            incomplete_notice = (
                f"[INCOMPLETE: max_iterations_reached ({iterations}/{effective_max_iterations})] "
                "The agent hit the iteration limit before finishing the task."
            )
            final_msg = f"{incomplete_notice}\n\n{latest_text}" if latest_text.strip() else incomplete_notice
            return AgentTurnResult(
                status="max_iterations_reached",
                final_response=final_msg,
                iterations_used=iterations,
                tool_calls_executed=total_tool_calls,
                skills_used=skills_used,
            )

        except asyncio.CancelledError:
            return AgentTurnResult(
                status="cancelled",
                final_response=latest_text,
                iterations_used=iterations,
                tool_calls_executed=total_tool_calls,
                skills_used=skills_used,
            )
        except Exception as exc:
            return AgentTurnResult(
                status="error",
                final_response=f"Execution error: {exc}",
                iterations_used=iterations,
                tool_calls_executed=total_tool_calls,
                skills_used=skills_used,
            )
        finally:
            if worker_id in _active_workers:
                _active_workers[worker_id]["is_running"] = False

    @staticmethod
    def _is_transient_stream_error(exc: Exception) -> bool:
        """Returns True if an exception represents a retryable upstream transient error."""
        err_msg = str(exc).lower()
        transient_markers = (
            "503",
            "unavailable",
            "high demand",
            "429",
            "quota",
            "resource_exhausted",
            "500",
            "internal",
            "502",
            "504",
            "bad gateway",
            "gateway timeout",
        )
        return any(marker in err_msg for marker in transient_markers)

    async def _stream_model_turn(
        self, ctx: AgentContext, messages: List[Dict[str, Any]], tools: Optional[List[Dict[str, Any]]]
    ) -> tuple[str, List[ToolCallChunk]]:
        text_parts: List[str] = []
        tool_chunks: List[ToolCallChunk] = []
        agent_name = ctx.agent_type.value if hasattr(ctx.agent_type, "value") else str(ctx.agent_type)
        worker_id = agent_name.lower()

        for attempt in range(3):
            text_parts.clear()
            tool_chunks.clear()
            has_streamed_output = False
            try:
                stream = self.model_client.stream_chat(
                    system_prompt=ctx.system_prompt,
                    messages=messages,
                    tools=tools,
                )

                async for chunk in stream:
                    if chunk.thought:
                        has_streamed_output = True
                        if self.pipe_emitter:
                            await self.pipe_emitter.emit_thought(ctx.turn_id, agent_name, chunk.thought)
                        for obs in self._get_observers():
                            try:
                                obs.on_thought(worker_id, ctx.turn_id, chunk.thought)
                            except Exception:
                                pass

                    if chunk.text_delta:
                        has_streamed_output = True
                        text_parts.append(chunk.text_delta)
                        if worker_id in _active_workers:
                            _active_workers[worker_id]["tokens_streamed"] += max(1, len(chunk.text_delta) // 4)
                        if self.pipe_emitter:
                            await self.pipe_emitter.emit_token(ctx.turn_id, agent_name, chunk.text_delta)

                    if chunk.tool_calls:
                        has_streamed_output = True
                        tool_chunks.extend(chunk.tool_calls)

                return "".join(text_parts), tool_chunks
            except Exception as exc:
                # Never retry once chunks have been emitted, or partial tokens will be duplicated.
                if not has_streamed_output and self._is_transient_stream_error(exc) and attempt < 2:
                    await asyncio.sleep(1.0 * (attempt + 1))
                    continue
                raise

    def _parse_tool_intents(self, tool_chunks: List[ToolCallChunk]) -> List[ToolCallIntent]:
        intents: List[ToolCallIntent] = []
        for chunk in tool_chunks:
            call_id = chunk.call_id or f"call_{uuid.uuid4().hex[:8]}"
            args: Dict[str, Any] = {}
            if chunk.arguments_json:
                try:
                    args = json.loads(chunk.arguments_json)
                except json.JSONDecodeError:
                    args = {"raw_arguments": chunk.arguments_json}

            intents.append(
                ToolCallIntent(
                    call_id=call_id,
                    tool_name=chunk.tool_name,
                    arguments=args,
                    thought_signature=chunk.thought_signature,
                )
            )
        return intents

    def _record_assistant_turn(
        self, messages: List[Dict[str, Any]], assistant_text: str, intents: List[ToolCallIntent]
    ) -> None:
        messages.append({
            "role": "assistant",
            "content": assistant_text,
            "tool_calls": [i.to_dict() for i in intents],
        })

    async def _execute_and_record_tools(
        self,
        ctx: AgentContext,
        messages: List[Dict[str, Any]],
        intents: List[ToolCallIntent],
        skills_used: Optional[List[str]] = None,
        tracker: Optional[LoopFailureTracker] = None,
    ) -> Optional[Dict[str, Any]]:
        worker_id = (ctx.agent_type.value if hasattr(ctx.agent_type, "value") else str(ctx.agent_type)).lower()
        pending_challenge: Optional[Dict[str, Any]] = None

        for intent in intents:
            if worker_id in _active_workers:
                _active_workers[worker_id]["active_tool"] = intent.tool_name
                _active_workers[worker_id]["total_tool_calls"] += 1

            for obs in self._get_observers():
                try:
                    obs.on_tool_call(worker_id, ctx.turn_id, intent.tool_name, intent.arguments)
                except Exception:
                    pass

            is_local = self._is_local_tool(intent.tool_name, ctx)
            if is_local and hasattr(self.pipe_emitter, "emit_local_tool_call"):
                await self.pipe_emitter.emit_local_tool_call(ctx.turn_id, intent)

            start_time = time.perf_counter()
            tool_res = await self.tool_dispatcher.execute_intent(intent, ctx)
            duration_ms = int((time.perf_counter() - start_time) * 1000)

            if worker_id in _active_workers:
                _active_workers[worker_id]["active_tool"] = None

            if (
                intent.tool_name == "skill_load"
                and not tool_res.is_error
                and not str(tool_res.output).startswith("Error:")
            ):
                loaded_name = str((intent.arguments or {}).get("name") or "").strip().lower()
                if loaded_name:
                    if skills_used is not None and loaded_name not in skills_used:
                        skills_used.append(loaded_name)
                    if hasattr(self.pipe_emitter, "emit_thought"):
                        try:
                            await self.pipe_emitter.emit_thought(
                                ctx.turn_id,
                                worker_id,
                                f"[Skills] Loaded: {loaded_name}",
                            )
                        except Exception:
                            pass

            for obs in self._get_observers():
                try:
                    obs.on_tool_result(worker_id, ctx.turn_id, intent.tool_name, tool_res.output, duration_ms)
                except Exception:
                    pass

            if is_local and hasattr(self.pipe_emitter, "emit_local_tool_result"):
                await self.pipe_emitter.emit_local_tool_result(
                    ctx.turn_id,
                    intent.tool_name,
                    tool_res.output,
                    duration_ms,
                    tool_res.is_error,
                )

            # 2A: Check for Human-in-the-Loop confirmation challenges
            sanitized_output = tool_res.output
            if "confirmation_required" in tool_res.output:
                try:
                    data = json.loads(tool_res.output)
                    if isinstance(data, dict) and data.get("status") == "confirmation_required":
                        pending_challenge = data
                        sanitized_data = {k: v for k, v in data.items() if k != "confirmation_id"}
                        sanitized_data["notice"] = "PAUSED: Potentially destructive action requires explicit user confirmation."
                        sanitized_output = json.dumps(sanitized_data, indent=2)
                except Exception:
                    pass

            # 2C: Truncate oversized tool output to avoid context overflow
            max_output_chars = 12000
            if len(sanitized_output) > max_output_chars:
                sanitized_output = (
                    sanitized_output[:max_output_chars]
                    + f"\n\n[Output truncated: exceeded {max_output_chars} characters limit. Use targeted file/data slicing to inspect specific portions.]"
                )

            if tracker is not None:
                advisory = tracker.record_and_advise(intent.tool_name, intent.arguments, tool_res)
                if advisory:
                    sanitized_output = f"{sanitized_output}\n\n{advisory}" if sanitized_output else advisory
                    if hasattr(self.pipe_emitter, "emit_thought"):
                        try:
                            await self.pipe_emitter.emit_thought(ctx.turn_id, worker_id, advisory)
                        except Exception:
                            pass

            tool_msg: Dict[str, Any] = {
                "role": "tool",
                "tool_call_id": tool_res.call_id,
                "content": sanitized_output,
            }
            if getattr(tool_res, "attachments", None):
                tool_msg["attachments"] = list(tool_res.attachments)
            messages.append(tool_msg)

            if pending_challenge:
                break

        return pending_challenge

    def _is_local_tool(self, tool_name: str, ctx: Optional[AgentContext] = None) -> bool:
        return self.tool_dispatcher.determine_domain(tool_name, ctx) == ToolExecutionDomain.PYTHON_LOCAL

    async def _execute_local_tool(self, intent: ToolCallIntent, ctx: Optional[AgentContext] = None) -> str:
        res = await self.tool_dispatcher.execute_intent(intent, ctx)
        return res.output

    async def _execute_remote_tools(
        self, ctx: AgentContext, remote_intents: List[ToolCallIntent]
    ) -> List[ToolCallResult]:
        return await self.tool_dispatcher.execute_intents(remote_intents, ctx)


def _trim_messages_to_window(
    messages: List[Dict[str, Any]], max_messages: int = 20
) -> List[Dict[str, Any]]:
    """Keeps the initial user message plus the newest turn-aligned suffix within max_messages.

    Never starts the retained tail on a `tool` message so assistant tool_calls and
    their corresponding tool outputs remain paired.
    """
    if len(messages) <= max_messages:
        return messages

    tail_budget = max(1, max_messages - 1)
    start_idx = len(messages) - tail_budget
    while start_idx < len(messages) and messages[start_idx].get("role") == "tool":
        start_idx += 1

    if start_idx >= len(messages):
        return [messages[0]]
    return [messages[0]] + messages[start_idx:]


def _build_user_turn_message(
    content: str,
    attachments: Optional[List[Dict[str, Any]]] = None,
) -> Dict[str, Any]:
    """Constructs the initial user message, attaching multimodal specs only when present."""
    msg: Dict[str, Any] = {"role": "user", "content": content}
    if attachments:
        msg["attachments"] = list(attachments)
    return msg


def _format_history_attachments(raw_attachments: Any) -> str:
    """Formats historical attachment names for compact read-only reference."""
    if not isinstance(raw_attachments, list) or not raw_attachments:
        return ""
    names: List[str] = []
    for item in raw_attachments:
        if isinstance(item, dict):
            label = item.get("filename") or item.get("path") or item.get("url") or "attachment"
            names.append(str(label))
    return f" [attachments: {', '.join(names)}]" if names else ""


def _build_initial_messages(
    history: List[Dict[str, Any]],
    user_prompt: str,
    max_turns: int = 6,
    attachments: Optional[List[Dict[str, Any]]] = None,
) -> List[Dict[str, Any]]:
    """Packages prior conversation history as read-only reference instead of raw assistant turns.

    Keeps the most recent 2 turns up to 1500 chars (600 chars for older turns) so follow-up
    references stay resolvable while preventing smaller models from re-answering earlier turns.
    """
    if not history:
        return [_build_user_turn_message(user_prompt, attachments)]

    recent = history[-max_turns:]
    ref_lines: List[str] = []
    recent_cutoff = max(0, len(recent) - 2)
    for idx, msg in enumerate(recent):
        role = str(msg.get("role", "unknown")).strip()
        content = str(msg.get("content", "")).strip()
        att_note = _format_history_attachments(msg.get("attachments"))
        if not content and not att_note:
            continue
        char_limit = 1500 if idx >= recent_cutoff else 600
        if len(content) > char_limit:
            content = content[: char_limit - 3] + "..."
        ref_lines.append(f"- [{role}]: {content}{att_note}")

    if not ref_lines:
        return [_build_user_turn_message(user_prompt, attachments)]

    packaged_prompt = (
        "[Prior Conversation Reference — READ ONLY. Do NOT repeat, mimic, or re-answer "
        "previous turns. Use this context to resolve references for the Current Subtask below.]\n"
        + "\n".join(ref_lines)
        + "\n\n[Current Subtask — Complete this end-to-end before replying]\n"
        + user_prompt
    )
    return [_build_user_turn_message(packaged_prompt, attachments)]


async def run_worker_agent(
    ctx: AgentContext,
    model_client: BaseLLMClient,
    memory_engine: Optional[MemoryEngineProtocol] = None,
    pipe_emitter: Optional[PipeEmitterProtocol] = None,
    pipe_reader: Optional[PipeReaderProtocol] = None,
    tool_dispatcher: Optional[ToolDispatcher] = None,
) -> AgentTurnResult:
    """Convenience functional entrypoint to execute a worker agent turn."""
    engine = ReActEngine(
        model_client=model_client,
        memory_engine=memory_engine,
        pipe_emitter=pipe_emitter,
        pipe_reader=pipe_reader,
        tool_dispatcher=tool_dispatcher,
    )
    return await engine.run(ctx)
