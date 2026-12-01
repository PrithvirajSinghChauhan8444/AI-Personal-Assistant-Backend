"""Attachment resolution, file loading, and base64 encoding utilities."""

from __future__ import annotations

import base64
from dataclasses import dataclass
import os
from pathlib import Path
from typing import Any, List, Optional, Union

from src.models.types import MediaAttachment, MediaType, ModelEngineError

from .mime import classify_media_type, infer_mime_type

INLINE_SIZE_THRESHOLD_BYTES = 18 * 1024 * 1024


@dataclass(frozen=True)
class ResolvedAttachment:
    """Normalized attachment ready for provider-specific serialization."""

    mime_type: str
    media_type: Optional[MediaType]
    filename: str
    path: Optional[str] = None
    url: Optional[str] = None
    data: Optional[bytes] = None
    size_bytes: int = 0

    def read_bytes(self) -> bytes:
        """Returns raw bytes from memory or disk."""
        if self.data is not None:
            return self.data
        if not self.path:
            raise ModelEngineError(f"Attachment '{self.filename}' has neither data bytes nor a local file path.")
        file_path = Path(self.path).expanduser()
        if not file_path.is_file():
            raise ModelEngineError(f"Attachment file not found: {file_path}")
        return file_path.read_bytes()

    def to_base64(self) -> str:
        """Encodes attachment bytes as a standard ASCII base64 string."""
        return base64.b64encode(self.read_bytes()).decode("ascii")

    def to_data_uri(self) -> str:
        """Builds an RFC 2397 data URI for inline transport."""
        return f"data:{self.mime_type};base64,{self.to_base64()}"

    def is_large_file(self, threshold_bytes: int = INLINE_SIZE_THRESHOLD_BYTES) -> bool:
        """Returns True when payload size exceeds the inline threshold."""
        return self.size_bytes > threshold_bytes


def coerce_attachment(raw: Union[MediaAttachment, dict, Any]) -> MediaAttachment:
    """Converts a dict or MediaAttachment into a MediaAttachment instance."""
    if isinstance(raw, MediaAttachment):
        return raw
    if isinstance(raw, dict):
        return MediaAttachment(
            path=raw.get("path"),
            data=raw.get("data"),
            mime_type=raw.get("mime_type"),
            url=raw.get("url"),
            filename=raw.get("filename"),
        )
    raise ModelEngineError(f"Unsupported attachment specification type: {type(raw).__name__}")


def resolve_attachment(raw: Union[MediaAttachment, dict, Any], *, eager_read: bool = False) -> ResolvedAttachment:
    """Validates and normalizes a raw attachment without forcing unnecessary disk reads."""
    att = coerce_attachment(raw)
    resolved_path: Optional[str] = None
    size_bytes = len(att.data) if att.data is not None else 0

    if att.path:
        expanded = Path(att.path).expanduser()
        if not expanded.is_file():
            raise ModelEngineError(f"Attachment file not found: {expanded}")
        resolved_path = str(expanded)
        if att.data is None:
            size_bytes = expanded.stat().st_size

    if att.data is None and not resolved_path and not att.url:
        raise ModelEngineError("MediaAttachment must specify at least one of: path, data, or url.")

    mime_type = infer_mime_type(
        explicit_mime=att.mime_type,
        path=resolved_path,
        filename=att.filename,
        url=att.url,
    )
    filename = att.filename or (
        os.path.basename(resolved_path) if resolved_path else (os.path.basename(att.url or "") or "attachment")
    )

    loaded_data = att.data
    if eager_read and loaded_data is None and resolved_path:
        loaded_data = Path(resolved_path).read_bytes()

    return ResolvedAttachment(
        mime_type=mime_type,
        media_type=classify_media_type(mime_type),
        filename=filename,
        path=resolved_path,
        url=att.url,
        data=loaded_data,
        size_bytes=size_bytes,
    )


def resolve_message_attachments(
    raw_attachments: Optional[List[Any]],
    *,
    eager_read: bool = False,
) -> List[ResolvedAttachment]:
    """Resolves a list of attachment specs attached to a chat message."""
    if not raw_attachments:
        return []
    return [resolve_attachment(item, eager_read=eager_read) for item in raw_attachments]
