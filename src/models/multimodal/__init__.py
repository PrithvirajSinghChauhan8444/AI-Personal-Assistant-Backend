"""Multimodal attachment resolution, capability checks, and provider formatters."""

from .capabilities import PROVIDER_CAPABILITIES, ProviderMediaCapabilities, validate_provider_media
from .formatters import (
    build_anthropic_content,
    build_google_media_parts,
    build_ollama_message_fields,
    build_openai_content,
)
from .loader import (
    INLINE_SIZE_THRESHOLD_BYTES,
    ResolvedAttachment,
    coerce_attachment,
    resolve_attachment,
    resolve_message_attachments,
)
from .mime import classify_media_type, infer_mime_type

__all__ = [
    "INLINE_SIZE_THRESHOLD_BYTES",
    "PROVIDER_CAPABILITIES",
    "ProviderMediaCapabilities",
    "ResolvedAttachment",
    "build_anthropic_content",
    "build_google_media_parts",
    "build_ollama_message_fields",
    "build_openai_content",
    "classify_media_type",
    "coerce_attachment",
    "infer_mime_type",
    "resolve_attachment",
    "resolve_message_attachments",
    "validate_provider_media",
]
