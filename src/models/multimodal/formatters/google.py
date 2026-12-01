"""Google Gemini multimodal part formatter using google-genai types and Files API."""

from __future__ import annotations

import asyncio
from typing import Any, List, Optional

from src.models.types import MediaType, ModelEngineError, ModelProvider

from ..capabilities import validate_provider_media
from ..loader import ResolvedAttachment, resolve_message_attachments

_PROCESSING_POLL_INTERVAL_SECONDS = 1.0
_MAX_PROCESSING_WAIT_ATTEMPTS = 60


async def _wait_for_active_file(client: Any, uploaded_file: Any) -> Any:
    """Polls Gemini Files API until a newly uploaded video/file finishes processing."""
    current = uploaded_file
    for _ in range(_MAX_PROCESSING_WAIT_ATTEMPTS):
        state = getattr(current, "state", None)
        state_name = getattr(state, "name", state)
        if state_name is None or str(state_name).upper() == "ACTIVE":
            return current
        if str(state_name).upper() == "FAILED":
            raise ModelEngineError(f"Gemini file processing failed for '{getattr(current, 'name', 'upload')}'.")
        await asyncio.sleep(_PROCESSING_POLL_INTERVAL_SECONDS)
        current = await client.aio.files.get(name=current.name)
    raise ModelEngineError(f"Timed out waiting for Gemini file '{getattr(current, 'name', 'upload')}' to become ACTIVE.")


async def _attachment_to_part(
    types_module: Any,
    client: Any,
    att: ResolvedAttachment,
) -> Any:
    """Converts a single resolved attachment into a Gemini Part."""
    media_type = validate_provider_media(ModelProvider.GOOGLE, att.mime_type)

    if att.url and att.data is None and not att.path:
        return types_module.Part.from_uri(file_uri=att.url, mime_type=att.mime_type)

    should_upload = bool(att.path) and (media_type == MediaType.VIDEO or att.is_large_file())
    if should_upload and client is not None:
        uploaded = await client.aio.files.upload(file=att.path)
        active = await _wait_for_active_file(client, uploaded)
        file_uri = getattr(active, "uri", None)
        if not file_uri:
            raise ModelEngineError(f"Gemini Files API upload returned no URI for '{att.filename}'.")
        resolved_mime = getattr(active, "mime_type", None) or att.mime_type
        return types_module.Part.from_uri(file_uri=file_uri, mime_type=resolved_mime)

    return types_module.Part.from_bytes(data=att.read_bytes(), mime_type=att.mime_type)


async def build_google_media_parts(
    types_module: Any,
    client: Any,
    raw_attachments: Optional[List[Any]],
) -> List[Any]:
    """Converts raw attachments into validated Gemini Part objects."""
    resolved = resolve_message_attachments(raw_attachments)
    if not resolved:
        return []
    parts: List[Any] = []
    for att in resolved:
        parts.append(await _attachment_to_part(types_module, client, att))
    return parts
