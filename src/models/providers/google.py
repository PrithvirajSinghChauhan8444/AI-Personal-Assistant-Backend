"""Google Gemini LLM provider using modern google-genai SDK with streaming and thoughts."""

import asyncio
import json
import os
import sys
from typing import Any, AsyncIterator, Dict, List, Optional
from uuid import uuid4

from ..base import BaseLLMClient
from ..multimodal import build_google_media_parts
from ..runtime_config import (
    load_fallback_model_names,
    load_models_settings,
    parse_thinking_kwargs,
    resolve_thinking_options,
)
from ..types import (
    AuthenticationError,
    ModelEngineError,
    ProviderConnectionError,
    QuotaExceededError,
    StreamChunk,
    ToolCallChunk,
)


class GoogleClient(BaseLLMClient):
    """Client for Google Gemini models via google-genai SDK."""

    def __init__(
        self,
        model_name: str = "gemini-2.5-flash",
        temperature: float = 0.0,
        api_key: Optional[str] = None,
        fallback_models: Optional[List[str]] = None,
        **kwargs: Any,
    ) -> None:
        super().__init__(model_name=model_name, temperature=temperature, **kwargs)
        self.api_key = api_key or os.environ.get("GEMINI_API_KEY")
        if not self.api_key:
            raise AuthenticationError("GEMINI_API_KEY is not configured in environment or client.")

        self._client = self._build_client()

        models_cfg = load_models_settings()
        if fallback_models is None:
            fallbacks = load_fallback_model_names(models_cfg)
            fallback_models = fallbacks or ["gemini-2.5-flash", "gemini-2.5-pro", "gemini-2.5-flash-lite"]
        self.fallback_models = fallback_models
        self.thinking = resolve_thinking_options(parse_thinking_kwargs(kwargs), models_cfg=models_cfg)

    async def stream_chat(
        self,
        system_prompt: str,
        messages: List[Dict[str, Any]],
        tools: Optional[List[Dict[str, Any]]] = None,
    ) -> AsyncIterator[StreamChunk]:
        """Streams text deltas, thoughts, and tool call invocations from Gemini with automatic quota fallback."""
        from google.genai import types

        formatted_contents = await self._format_messages_async(types, messages)
        models_to_try = self._candidate_models()

        for attempt_idx, candidate_model in enumerate(models_to_try):
            streamed_any_chunks = False
            emitted_payload = False
            last_finish_reason = None
            block_reason = None
            try:
                response_stream = await asyncio.wait_for(
                    self._open_model_stream(
                        types, candidate_model, formatted_contents, system_prompt, tools
                    ),
                    timeout=self.timeout_seconds,
                )

                async for chunk in _iter_stream_with_timeout(response_stream, self.timeout_seconds):
                    pf = getattr(chunk, "prompt_feedback", None)
                    if pf and getattr(pf, "block_reason", None):
                        block_reason = getattr(pf, "block_reason", None)

                    for candidate in getattr(chunk, "candidates", []) or []:
                        finish_reason = getattr(candidate, "finish_reason", None)
                        if finish_reason:
                            last_finish_reason = finish_reason
                        content = getattr(candidate, "content", None)
                        if not content or not getattr(content, "parts", None):
                            continue

                        for part in content.parts:
                            # Extract reasoning thought delta if present
                            if getattr(part, "thought", False) and getattr(part, "text", None):
                                streamed_any_chunks = True
                                yield StreamChunk(thought=part.text)
                            elif getattr(part, "text", None):
                                streamed_any_chunks = True
                                emitted_payload = True
                                yield StreamChunk(text_delta=part.text)

                            # Extract function/tool call intents
                            function_call = getattr(part, "function_call", None)
                            if function_call:
                                streamed_any_chunks = True
                                emitted_payload = True
                                call_id = getattr(function_call, "id", None) or f"call_{uuid4().hex[:12]}"
                                tool_name = getattr(function_call, "name", "")
                                args_dict = dict(getattr(function_call, "args", {}) or {})
                                thought_sig = getattr(part, "thought_signature", None)
                                yield StreamChunk(
                                    tool_calls=[
                                        ToolCallChunk(
                                            call_id=call_id,
                                            tool_name=tool_name,
                                            arguments_json=json.dumps(args_dict),
                                            thought_signature=thought_sig,
                                        )
                                    ]
                                )

                    # Track token usage if reported in chunk metadata
                    usage = getattr(chunk, "usage_metadata", None)
                    if usage:
                        prompt_tokens = getattr(usage, "prompt_token_count", None)
                        completion_tokens = getattr(usage, "candidates_token_count", None)
                        if prompt_tokens or completion_tokens:
                            yield StreamChunk(
                                prompt_tokens=prompt_tokens,
                                completion_tokens=completion_tokens,
                            )

                if emitted_payload:
                    return
                raise ModelEngineError(
                    _format_empty_response_error(candidate_model, last_finish_reason, block_reason)
                )

            except Exception as exc:
                self._reset_client_if_connection_error(exc)
                if self._is_recoverable_error(exc) and not streamed_any_chunks and attempt_idx + 1 < len(models_to_try):
                    next_model = models_to_try[attempt_idx + 1]
                    sys.stderr.write(
                        f"[GoogleClient] Model '{candidate_model}' returned transient error ({exc}). "
                        f"Auto-falling back to '{next_model}'...\n"
                    )
                    await asyncio.sleep(0.5)
                    continue

                self._handle_exception(exc)

    async def generate(
        self,
        system_prompt: str,
        user_prompt: str,
        tools: Optional[List[Dict[str, Any]]] = None,
        attachments: Optional[List[Any]] = None,
    ) -> str:
        """Generates a complete response, safely discarding partial output on mid-stream fallback."""
        from google.genai import types

        user_message: Dict[str, Any] = {"role": "user", "content": user_prompt}
        if attachments:
            user_message["attachments"] = attachments
        messages = [user_message]
        formatted_contents = await self._format_messages_async(types, messages)
        models_to_try = self._candidate_models()

        for attempt_idx, candidate_model in enumerate(models_to_try):
            text_parts: List[str] = []
            try:
                response_stream = await asyncio.wait_for(
                    self._open_model_stream(
                        types, candidate_model, formatted_contents, system_prompt, tools
                    ),
                    timeout=self.timeout_seconds,
                )
                async for chunk in _iter_stream_with_timeout(response_stream, self.timeout_seconds):
                    for candidate in getattr(chunk, "candidates", []) or []:
                        content = getattr(candidate, "content", None)
                        if not content or not getattr(content, "parts", None):
                            continue
                        for part in content.parts:
                            if not getattr(part, "thought", False) and getattr(part, "text", None):
                                text_parts.append(part.text)
                return "".join(text_parts)
            except Exception as exc:
                self._reset_client_if_connection_error(exc)
                if self._is_recoverable_error(exc) and attempt_idx + 1 < len(models_to_try):
                    next_model = models_to_try[attempt_idx + 1]
                    sys.stderr.write(
                        f"[GoogleClient] Model '{candidate_model}' failed during generation ({exc}). "
                        f"Discarding partial output and falling back to '{next_model}'...\n"
                    )
                    await asyncio.sleep(0.5)
                    continue
                self._handle_exception(exc)
        return ""

    def _build_client(self) -> Any:
        """Constructs a Gemini SDK client configured with request timeouts."""
        from google import genai
        from google.genai import types

        timeout_ms = int(max(float(self.timeout_seconds), 1.0) * 1000)
        return genai.Client(
            api_key=self.api_key,
            http_options=types.HttpOptions(timeout=timeout_ms),
        )

    def _reset_client_if_connection_error(self, exc: Exception) -> None:
        """Discards pooled HTTP connections after a timeout or transport failure."""
        if isinstance(exc, (asyncio.TimeoutError, TimeoutError)):
            self._client = self._build_client()
            return
        err_msg = str(exc).lower()
        if any(tok in err_msg for tok in ("timeout", "timed out", "connecterror", "connection", "reset", "closed", "broken pipe")):
            self._client = self._build_client()

    def _candidate_models(self) -> List[str]:
        """Returns the ordered list of primary and fallback model names."""
        models_to_try = [self.model_name]
        for fb in self.fallback_models:
            if fb != self.model_name and fb not in models_to_try:
                models_to_try.append(fb)
        return models_to_try

    @staticmethod
    def _is_recoverable_error(exc: Exception) -> bool:
        """Returns True if the exception represents a transient quota, server, timeout, or empty-stream error."""
        if isinstance(exc, (asyncio.TimeoutError, TimeoutError)):
            return True
        err_msg = str(exc).lower()
        return (
            "429" in err_msg
            or "quota" in err_msg
            or "resource_exhausted" in err_msg
            or "503" in err_msg
            or "unavailable" in err_msg
            or "high demand" in err_msg
            or "500" in err_msg
            or "internal" in err_msg
            or "502" in err_msg
            or "504" in err_msg
            or "bad gateway" in err_msg
            or "gateway timeout" in err_msg
            or "empty response" in err_msg
            or "timeout" in err_msg
            or "timed out" in err_msg
            or "connecterror" in err_msg
            or "connection reset" in err_msg
            or "remoteprotocolerror" in err_msg
        )

    async def _format_messages_async(self, types_module: Any, messages: List[Dict[str, Any]]) -> List[Any]:
        """Converts chat history into Gemini contents, resolving any multimodal attachments."""
        contents: List[Any] = []
        call_name_map: Dict[str, str] = {}

        for msg in messages:
            parts = self._build_base_message_parts(types_module, msg, call_name_map)
            attachments = msg.get("attachments")
            if attachments:
                media_parts = await build_google_media_parts(types_module, self._client, attachments)
                parts.extend(media_parts)
            if parts:
                role = msg.get("role", "user")
                mapped_role = "user" if role == "tool" else ("model" if role in ("assistant", "model") else "user")
                contents.append(types_module.Content(role=mapped_role, parts=parts))

        return contents

    def _format_messages(self, types_module: Any, messages: List[Dict[str, Any]]) -> List[Any]:
        """Converts generic chat history into Gemini contents format with function call & response support."""
        contents: List[Any] = []
        call_name_map: Dict[str, str] = {}

        for msg in messages:
            parts = self._build_base_message_parts(types_module, msg, call_name_map)
            if parts:
                role = msg.get("role", "user")
                mapped_role = "user" if role == "tool" else ("model" if role in ("assistant", "model") else "user")
                contents.append(types_module.Content(role=mapped_role, parts=parts))

        return contents

    def _build_base_message_parts(
        self,
        types_module: Any,
        msg: Dict[str, Any],
        call_name_map: Dict[str, str],
    ) -> List[Any]:
        """Builds text, function response, and function call parts for a single chat message."""
        role = msg.get("role", "user")
        content = msg.get("content", "")
        parts: List[Any] = []

        if role == "tool":
            call_id = msg.get("tool_call_id") or msg.get("call_id") or ""
            fn_name = call_name_map.get(call_id, "tool_result")
            parts.append(
                types_module.Part.from_function_response(
                    name=fn_name,
                    response={"output": str(content)},
                )
            )
            return parts

        if content:
            parts.append(types_module.Part.from_text(text=str(content)))

        for tc in msg.get("tool_calls") or []:
            fn = tc.get("function", {})
            fn_name = fn.get("name", "")
            args = fn.get("arguments", {})
            if isinstance(args, str):
                try:
                    args = json.loads(args)
                except Exception:
                    args = {"raw": args}
            if tc.get("id"):
                call_name_map[tc["id"]] = fn_name

            parts.append(self._build_function_call_part(types_module, fn_name, args, tc.get("thought_signature")))

        return parts

    @staticmethod
    def _build_function_call_part(
        types_module: Any,
        fn_name: str,
        args: Any,
        raw_signature: Any,
    ) -> Any:
        """Builds a Gemini FunctionCall Part, preserving thought_signature only when present."""
        part_kwargs: Dict[str, Any] = {
            "function_call": types_module.FunctionCall(name=fn_name, args=args),
        }
        if isinstance(raw_signature, str) and raw_signature:
            part_kwargs["thought_signature"] = raw_signature.encode("utf-8")
        elif isinstance(raw_signature, (bytes, bytearray)) and raw_signature:
            part_kwargs["thought_signature"] = bytes(raw_signature)
        return types_module.Part(**part_kwargs)

    async def _open_model_stream(
        self,
        types_module: Any,
        candidate_model: str,
        formatted_contents: List[Any],
        system_prompt: str,
        tools: Optional[List[Dict[str, Any]]],
    ) -> Any:
        """Opens a Gemini stream, retrying without thinking_config if unsupported by the model."""
        config = self._build_config(types_module, system_prompt, tools, include_thinking=True)
        try:
            return await self._client.aio.models.generate_content_stream(
                model=candidate_model,
                contents=formatted_contents,
                config=config,
            )
        except Exception as exc:
            if getattr(config, "thinking_config", None) is not None and self._is_unsupported_thinking_error(exc):
                fallback_config = self._build_config(types_module, system_prompt, tools, include_thinking=False)
                return await self._client.aio.models.generate_content_stream(
                    model=candidate_model,
                    contents=formatted_contents,
                    config=fallback_config,
                )
            raise

    @staticmethod
    def _is_unsupported_thinking_error(exc: Exception) -> bool:
        """Returns True if Gemini rejected thinking_config for the target model."""
        err_msg = str(exc).lower()
        if "thinking" not in err_msg:
            return False
        return (
            "400" in err_msg
            or "invalid" in err_msg
            or "not supported" in err_msg
            or "unsupported" in err_msg
        )

    def _build_thinking_config(self, types_module: Any) -> Any:
        """Constructs ThinkingConfig from resolved options, or None if disabled/unset."""
        if self.thinking.enabled is False:
            return None

        has_explicit = any(
            v is not None
            for v in (
                self.thinking.enabled,
                self.thinking.include_thoughts,
                self.thinking.budget,
                self.thinking.level,
            )
        )
        if not has_explicit:
            return None

        tc_kwargs: Dict[str, Any] = {
            "include_thoughts": True if self.thinking.include_thoughts is None else self.thinking.include_thoughts,
        }
        if self.thinking.budget is not None:
            tc_kwargs["thinking_budget"] = self.thinking.budget
        elif self.thinking.level is not None:
            thinking_level_enum = getattr(types_module, "ThinkingLevel", None)
            if thinking_level_enum is not None and hasattr(thinking_level_enum, self.thinking.level):
                tc_kwargs["thinking_level"] = getattr(thinking_level_enum, self.thinking.level)
            else:
                tc_kwargs["thinking_level"] = self.thinking.level

        return types_module.ThinkingConfig(**tc_kwargs)

    def _build_config(
        self,
        types_module: Any,
        system_prompt: str,
        tools: Optional[List[Dict[str, Any]]],
        include_thinking: bool = True,
    ) -> Any:
        """Constructs GenerateContentConfig with temperature, thinking, and optional system instruction."""
        config_kwargs: Dict[str, Any] = {
            "temperature": self.temperature,
        }
        if system_prompt:
            config_kwargs["system_instruction"] = system_prompt

        if include_thinking:
            thinking_cfg = self._build_thinking_config(types_module)
            if thinking_cfg is not None:
                config_kwargs["thinking_config"] = thinking_cfg

        if tools:
            declarations: List[Dict[str, Any]] = []
            for t in tools:
                if "function" in t:
                    fn = t["function"]
                    declarations.append({
                        "name": fn.get("name"),
                        "description": fn.get("description"),
                        "parameters": _sanitize_schema_enums(fn.get("parameters")),
                    })
                elif "name" in t:
                    declarations.append(_sanitize_schema_enums(t))
            if declarations:
                config_kwargs["tools"] = [types_module.Tool(function_declarations=declarations)]

        return types_module.GenerateContentConfig(**config_kwargs)

    def _handle_exception(self, exc: Exception) -> None:
        """Categorizes and re-raises provider-specific errors into standard typed exceptions."""
        if isinstance(exc, ModelEngineError):
            raise exc
        if isinstance(exc, (asyncio.TimeoutError, TimeoutError)):
            raise ProviderConnectionError(
                f"Gemini streaming error: {type(exc).__name__} (timed out after {self.timeout_seconds}s)"
            ) from exc
        detail = str(exc).strip() or type(exc).__name__
        err_msg = detail.lower()
        if "429" in err_msg or "quota" in err_msg or "resource_exhausted" in err_msg:
            raise QuotaExceededError(f"Gemini quota exceeded: {detail}") from exc
        if "401" in err_msg or "403" in err_msg or "api_key" in err_msg or "permission" in err_msg:
            raise AuthenticationError(f"Gemini authentication failed: {detail}") from exc
        raise ProviderConnectionError(f"Gemini streaming error: {detail}") from exc


async def _iter_stream_with_timeout(
    response_stream: Any,
    chunk_timeout: float,
) -> AsyncIterator[Any]:
    """Yields chunks from an async response stream, failing if any chunk stalls beyond chunk_timeout."""
    iterator = response_stream.__aiter__()
    while True:
        try:
            chunk = await asyncio.wait_for(iterator.__anext__(), timeout=chunk_timeout)
        except StopAsyncIteration:
            return
        yield chunk


def _format_empty_response_error(model_name: str, finish_reason: Any, block_reason: Any) -> str:
    """Formats a clear diagnostic when Gemini ends a stream without text or tool calls."""
    details: List[str] = []
    if finish_reason:
        details.append(f"finish_reason={finish_reason}")
    if block_reason:
        details.append(f"block_reason={block_reason}")
    suffix = f" ({', '.join(details)})" if details else ""
    return f"Gemini model '{model_name}' returned an empty response with no text or tool calls{suffix}."


def _sanitize_schema_enums(node: Any) -> Any:
    """Strips empty string entries from JSON schema enum lists so Gemini never rejects them with 400."""
    if isinstance(node, list):
        return [_sanitize_schema_enums(item) for item in node]
    if not isinstance(node, dict):
        return node
    cleaned: Dict[str, Any] = {}
    for k, v in node.items():
        if k == "enum" and isinstance(v, list):
            non_empty = [item for item in v if not (isinstance(item, str) and item == "")]
            if non_empty:
                cleaned[k] = non_empty
            continue
        cleaned[k] = _sanitize_schema_enums(v)
    return cleaned
