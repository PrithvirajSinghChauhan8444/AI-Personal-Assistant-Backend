"""MIME type inference and media category classification helpers."""

from __future__ import annotations

import mimetypes
import os
from typing import Dict, Optional

from src.models.types import MediaType

EXTENSION_MIME_MAP: Dict[str, str] = {
    ".png": "image/png",
    ".jpg": "image/jpeg",
    ".jpeg": "image/jpeg",
    ".webp": "image/webp",
    ".gif": "image/gif",
    ".bmp": "image/bmp",
    ".pdf": "application/pdf",
    ".txt": "text/plain",
    ".md": "text/markdown",
    ".csv": "text/csv",
    ".json": "application/json",
    ".mp3": "audio/mpeg",
    ".wav": "audio/wav",
    ".ogg": "audio/ogg",
    ".m4a": "audio/mp4",
    ".flac": "audio/flac",
    ".aac": "audio/aac",
    ".mp4": "video/mp4",
    ".mov": "video/quicktime",
    ".webm": "video/webm",
    ".mkv": "video/x-matroska",
    ".avi": "video/x-msvideo",
}


def infer_mime_type(
    explicit_mime: Optional[str] = None,
    path: Optional[str] = None,
    filename: Optional[str] = None,
    url: Optional[str] = None,
) -> str:
    """Resolves a normalized MIME type from explicit input or file extension."""
    if explicit_mime and explicit_mime.strip():
        return explicit_mime.split(";", 1)[0].strip().lower()

    for candidate in (path, filename, url):
        if not candidate:
            continue
        clean_target = candidate.split("?", 1)[0].split("#", 1)[0]
        ext = os.path.splitext(clean_target)[1].lower()
        if ext in EXTENSION_MIME_MAP:
            return EXTENSION_MIME_MAP[ext]
        guessed, _ = mimetypes.guess_type(clean_target)
        if guessed:
            return guessed.lower()

    return "application/octet-stream"


def classify_media_type(mime_type: str) -> Optional[MediaType]:
    """Maps a MIME type to a high-level MediaType category."""
    clean = mime_type.split(";", 1)[0].strip().lower()
    if clean.startswith("image/"):
        return MediaType.IMAGE
    if clean.startswith("audio/"):
        return MediaType.AUDIO
    if clean.startswith("video/"):
        return MediaType.VIDEO
    if clean == "application/pdf" or clean.startswith("text/") or clean == "application/json":
        return MediaType.DOCUMENT
    return None
