"""Local Ollama LLM provider using direct async HTTP NDJSON streaming."""

import json
import os
from typing import Any, AsyncIterator, Dict, List, Optional
from uuid import uuid4

import httpx

from ..base import BaseLLMClient
from ..multimodal import build_ollama_message_fields
from ..types import (
    ModelEngineError,
    ModelNotFoundError,
    ProviderConnectionError,
    StreamChunk,
    ToolCallChunk,
)


class OllamaClient(BaseLLMClient):
    """Client for local Ollama instances (e.g. llama3.2, qwen2.5-coder, gemma4) via NDJSON."""

    DEFAULT_HOST = "http://localhost:11434"
    DEFAULT_TIMEOUT_SECONDS = 180.0

    def __init__(
        self,
        model_name: str = "llama3.2",
        temperature: float = 0.0,
        host: Optional[str] = None,
        think: Optional[bool] = None,
        format: Optional[Any] = None,
        **kwargs: Any,
    ) -> None:
        kwargs.setdefault("timeout_seconds", self.DEFAULT_TIMEOUT_SECONDS)
        super().__init__(model_name=model_name, temperature=temperature, **kwargs)
        self.host = (host or os.environ.get("OLLAMA_HOST") or self.DEFAULT_HOST).rstrip("/")
        self.think = self._resolve_think(think)
        self.response_format = format

    @staticmethod
    def _resolve_think(think: Optional[bool]) -> Optional[bool]:
        if think is not None:
            return think
        env_val = os.environ.get("OLLAMA_THINK", "").strip().lower()
        if env_val in ("1", "true", "yes"):
            return True
        if env_val in ("0", "false", "no"):
            return False
        return None

    async def stream_chat(
        self,
        system_prompt: str,
        messages: List[Dict[str, Any]],
        tools: Optional[List[Dict[str, Any]]] = None,
    ) -> AsyncIterator[StreamChunk]:
        """Streams text deltas, thoughts, and tool calls from local Ollama endpoint."""
        url = f"{self.host}/api/chat"
        payload = self._build_payload(system_prompt, messages, tools)

        try:
            async with httpx.AsyncClient(timeout=self.timeout_seconds) as client:
                async for chunk in self._stream_request(client, url, payload):
                    yield chunk
        except ModelEngineError:
            raise
        except Exception as exc:
            raise ProviderConnectionError(f"Failed to connect to Ollama at {self.host}: {exc}") from exc

    async def _stream_request(
        self,
        client: httpx.AsyncClient,
        url: str,
        payload: Dict[str, Any],
    ) -> AsyncIterator[StreamChunk]:
        """Executes streaming POST to Ollama, retrying without 'think' if unsupported."""
        async with client.stream("POST", url, json=payload) as response:
            if response.status_code == 400 and "think" in payload:
                err_text = (await response.aread()).decode("utf-8", "ignore")
                if "think" in err_text.lower():
                    fallback_payload = {k: v for k, v in payload.items() if k != "think"}
                    async for chunk in self._stream_request(client, url, fallback_payload):
                        yield chunk
                    return
                raise ProviderConnectionError(f"Ollama returned error status 400: {err_text}")
            if response.status_code == 404:
                err_text = await response.aread()
                raise ModelNotFoundError(f"Ollama model '{self.model_name}' not found: {err_text.decode('utf-8', 'ignore')}")
            if response.status_code != 200:
                err_text = await response.aread()
                raise ProviderConnectionError(f"Ollama returned error status {response.status_code}: {err_text.decode('utf-8', 'ignore')}")

            async for line in response.aiter_lines():
                line = line.strip()
                if not line:
                    continue

                try:
                    item = json.loads(line)
                except json.JSONDecodeError:
                    continue

                if item.get("error"):
                    raise ProviderConnectionError(f"Ollama error: {item['error']}")

                message = item.get("message", {})
                thinking = message.get("thinking", "")
                if thinking:
                    yield StreamChunk(thought=thinking)

                content = message.get("content", "")
                if content:
                    yield StreamChunk(text_delta=content)

                tool_calls = message.get("tool_calls", [])
                if tool_calls:
                    extracted = []
                    for tc in tool_calls:
                        fn = tc.get("function", {})
                        tool_name = fn.get("name", "")
                        args = fn.get("arguments", {})
                        args_json = json.dumps(args) if isinstance(args, dict) else str(args)
                        extracted.append(
                            ToolCallChunk(
                                call_id=f"call_{uuid4().hex[:12]}",
                                tool_name=tool_name,
                                arguments_json=args_json,
                            )
                        )
                    yield StreamChunk(tool_calls=extracted)

                if item.get("done", False):
                    prompt_tokens = item.get("prompt_eval_count")
                    eval_tokens = item.get("eval_count")
                    yield StreamChunk(
                        finish_reason="stop",
                        prompt_tokens=prompt_tokens,
                        completion_tokens=eval_tokens,
                    )

    def _build_payload(
        self,
        system_prompt: str,
        messages: List[Dict[str, Any]],
        tools: Optional[List[Dict[str, Any]]],
    ) -> Dict[str, Any]:
        """Constructs request payload for /api/chat with optional base64 images."""
        formatted_messages: List[Dict[str, Any]] = []
        if system_prompt:
            formatted_messages.append({"role": "system", "content": system_prompt})
        for msg in messages:
            role = msg.get("role", "user")
            text = str(msg.get("content", ""))
            content, images = build_ollama_message_fields(text, msg.get("attachments"))
            entry: Dict[str, Any] = {
                "role": role,
                "content": content,
            }
            if images:
                entry["images"] = images
            if msg.get("tool_calls"):
                entry["tool_calls"] = msg["tool_calls"]
            formatted_messages.append(entry)

        payload: Dict[str, Any] = {
            "model": self.model_name,
            "messages": formatted_messages,
            "stream": True,
            "options": {
                "temperature": self.temperature,
            },
        }

        if tools:
            payload["tools"] = tools
        if self.think is not None:
            payload["think"] = self.think
        if self.response_format is not None:
            payload["format"] = self.response_format

        return payload
