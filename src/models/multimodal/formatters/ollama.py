"""Ollama /api/chat multimodal message formatter."""

from __future__ import annotations

from typing import Any, List, Optional, Tuple

from src.models.types import ModelProvider

from ..capabilities import validate_provider_media
from ..loader import resolve_message_attachments


def build_ollama_message_fields(
    text: str,
    raw_attachments: Optional[List[Any]],
) -> Tuple[str, List[str]]:
    """Returns text content and base64 image list for Ollama /api/chat messages."""
    resolved = resolve_message_attachments(raw_attachments)
    if not resolved:
        return text, []

    images: List[str] = []
    for att in resolved:
        validate_provider_media(ModelProvider.OLLAMA, att.mime_type)
        images.append(att.to_base64())
    return text, images
