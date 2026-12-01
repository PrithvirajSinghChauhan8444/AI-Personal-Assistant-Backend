"""Declarative provider media capabilities and validation."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Dict, FrozenSet

from src.models.types import MediaType, ModelProvider, UnsupportedMediaError

from .mime import classify_media_type


@dataclass(frozen=True)
class ProviderMediaCapabilities:
    """Defines native multimodal formats accepted by an LLM provider."""

    supported_media_types: FrozenSet[MediaType]
    supported_image_mimes: FrozenSet[str]
    supported_document_mimes: FrozenSet[str]
    supported_audio_mimes: FrozenSet[str]
    supported_video_mimes: FrozenSet[str]


_COMMON_IMAGE_MIMES = frozenset({
    "image/png",
    "image/jpeg",
    "image/webp",
    "image/gif",
})

PROVIDER_CAPABILITIES: Dict[ModelProvider, ProviderMediaCapabilities] = {
    ModelProvider.GOOGLE: ProviderMediaCapabilities(
        supported_media_types=frozenset({
            MediaType.IMAGE,
            MediaType.DOCUMENT,
            MediaType.AUDIO,
            MediaType.VIDEO,
        }),
        supported_image_mimes=_COMMON_IMAGE_MIMES | frozenset({"image/bmp", "image/heic", "image/heif"}),
        supported_document_mimes=frozenset({"application/pdf", "text/plain", "text/markdown", "text/csv", "application/json"}),
        supported_audio_mimes=frozenset({"audio/mpeg", "audio/mp3", "audio/wav", "audio/ogg", "audio/mp4", "audio/aac", "audio/flac"}),
        supported_video_mimes=frozenset({"video/mp4", "video/quicktime", "video/webm", "video/x-matroska", "video/x-msvideo"}),
    ),
    ModelProvider.OPENAI: ProviderMediaCapabilities(
        supported_media_types=frozenset({
            MediaType.IMAGE,
            MediaType.DOCUMENT,
            MediaType.AUDIO,
        }),
        supported_image_mimes=_COMMON_IMAGE_MIMES,
        supported_document_mimes=frozenset({"application/pdf", "text/plain", "text/markdown", "text/csv", "application/json"}),
        supported_audio_mimes=frozenset({"audio/wav", "audio/mpeg", "audio/mp3"}),
        supported_video_mimes=frozenset(),
    ),
    ModelProvider.ANTHROPIC: ProviderMediaCapabilities(
        supported_media_types=frozenset({
            MediaType.IMAGE,
            MediaType.DOCUMENT,
        }),
        supported_image_mimes=_COMMON_IMAGE_MIMES,
        supported_document_mimes=frozenset({"application/pdf", "text/plain"}),
        supported_audio_mimes=frozenset(),
        supported_video_mimes=frozenset(),
    ),
    ModelProvider.OLLAMA: ProviderMediaCapabilities(
        supported_media_types=frozenset({MediaType.IMAGE}),
        supported_image_mimes=_COMMON_IMAGE_MIMES | frozenset({"image/bmp"}),
        supported_document_mimes=frozenset(),
        supported_audio_mimes=frozenset(),
        supported_video_mimes=frozenset(),
    ),
}


def validate_provider_media(provider: ModelProvider, mime_type: str) -> MediaType:
    """Validates that a provider natively supports the given MIME type."""
    caps = PROVIDER_CAPABILITIES.get(provider)
    if caps is None:
        raise UnsupportedMediaError(f"No media capability profile registered for provider '{provider.value}'.")

    media_type = classify_media_type(mime_type)
    if media_type is None or media_type not in caps.supported_media_types:
        raise UnsupportedMediaError(
            f"Provider '{provider.value}' does not natively support media type '{mime_type}'."
        )

    allowed_by_type = {
        MediaType.IMAGE: caps.supported_image_mimes,
        MediaType.DOCUMENT: caps.supported_document_mimes,
        MediaType.AUDIO: caps.supported_audio_mimes,
        MediaType.VIDEO: caps.supported_video_mimes,
    }
    allowed_mimes = allowed_by_type[media_type]
    if mime_type not in allowed_mimes:
        supported_str = ", ".join(sorted(allowed_mimes)) or "none"
        raise UnsupportedMediaError(
            f"Provider '{provider.value}' does not natively support '{mime_type}'. "
            f"Supported {media_type.value} formats: {supported_str}."
        )

    return media_type
