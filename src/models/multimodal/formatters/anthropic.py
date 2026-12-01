"""Anthropic Messages API multimodal content block formatter."""

from __future__ import annotations

from typing import Any, Dict, List, Optional, Union

from src.models.types import MediaType, ModelProvider, UnsupportedMediaError

from ..capabilities import validate_provider_media
from ..loader import ResolvedAttachment, resolve_message_attachments


def _attachment_to_anthropic_block(att: ResolvedAttachment) -> Dict[str, Any]:
    """Serializes one resolved attachment into an Anthropic content block."""
    media_type = validate_provider_media(ModelProvider.ANTHROPIC, att.mime_type)

    if media_type == MediaType.IMAGE:
        if att.url and att.data is None and not att.path:
            return {
                "type": "image",
                "source": {"type": "url", "url": att.url},
            }
        return {
            "type": "image",
            "source": {
                "type": "base64",
                "media_type": att.mime_type,
                "data": att.to_base64(),
            },
        }

    if att.mime_type == "application/pdf":
        if att.url and att.data is None and not att.path:
            return {
                "type": "document",
                "source": {"type": "url", "url": att.url},
            }
        return {
            "type": "document",
            "source": {
                "type": "base64",
                "media_type": "application/pdf",
                "data": att.to_base64(),
            },
        }

    if att.mime_type == "text/plain":
        return {
            "type": "document",
            "source": {
                "type": "text",
                "media_type": "text/plain",
                "data": att.read_bytes().decode("utf-8", errors="replace"),
            },
        }

    raise UnsupportedMediaError(f"Provider 'anthropic' cannot serialize '{att.mime_type}'.")


def build_anthropic_content(
    text: str,
    raw_attachments: Optional[List[Any]],
) -> Union[str, List[Dict[str, Any]]]:
    """Builds plain text or Anthropic multimodal content block list."""
    resolved = resolve_message_attachments(raw_attachments)
    if not resolved:
        return text

    blocks: List[Dict[str, Any]] = [_attachment_to_anthropic_block(att) for att in resolved]
    if text:
        blocks.append({"type": "text", "text": text})
    return blocks
