"""OpenAI Chat Completions multimodal content formatter."""

from __future__ import annotations

from typing import Any, Dict, List, Optional, Union

from src.models.types import MediaType, ModelProvider, UnsupportedMediaError

from ..capabilities import validate_provider_media
from ..loader import ResolvedAttachment, resolve_message_attachments


def _attachment_to_openai_part(att: ResolvedAttachment) -> Dict[str, Any]:
    """Serializes one resolved attachment into an OpenAI content block."""
    media_type = validate_provider_media(ModelProvider.OPENAI, att.mime_type)

    if media_type == MediaType.IMAGE:
        image_url = att.url if (att.url and att.data is None and not att.path) else att.to_data_uri()
        return {
            "type": "image_url",
            "image_url": {"url": image_url},
        }

    if media_type == MediaType.AUDIO:
        audio_format = "wav" if att.mime_type == "audio/wav" else "mp3"
        return {
            "type": "input_audio",
            "input_audio": {
                "data": att.to_base64(),
                "format": audio_format,
            },
        }

    if att.mime_type == "application/pdf":
        return {
            "type": "file",
            "file": {
                "filename": att.filename,
                "file_data": att.to_data_uri(),
            },
        }

    if att.mime_type.startswith("text/") or att.mime_type == "application/json":
        decoded = att.read_bytes().decode("utf-8", errors="replace")
        return {
            "type": "text",
            "text": f"[Attached File: {att.filename}]\n{decoded}",
        }

    raise UnsupportedMediaError(f"Provider 'openai' cannot serialize '{att.mime_type}'.")


def build_openai_content(
    text: str,
    raw_attachments: Optional[List[Any]],
) -> Union[str, List[Dict[str, Any]]]:
    """Builds plain text or OpenAI multimodal content part list."""
    resolved = resolve_message_attachments(raw_attachments)
    if not resolved:
        return text

    parts: List[Dict[str, Any]] = []
    if text:
        parts.append({"type": "text", "text": text})
    for att in resolved:
        parts.append(_attachment_to_openai_part(att))
    return parts
