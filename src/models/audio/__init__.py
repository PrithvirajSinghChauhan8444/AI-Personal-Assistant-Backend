"""Local audio STT (faster-whisper) and TTS (Kokoro ONNX / Piper) engines."""

from __future__ import annotations

from importlib import import_module
from typing import Any

_SYNTHESIZER_EXPORTS = {
    "SpeechConfig",
    "SpeechSynthesisResult",
    "detect_language",
    "list_available_voices",
    "load_speech_config",
    "play_wav_audio",
    "resolve_models_dir",
    "synthesize_speech",
}

_SUMMARY_EXPORTS = {
    "deterministic_speech_condense",
    "needs_spoken_condensation",
    "prepare_spoken_response",
    "strip_markdown_for_speech",
}

_TRANSCRIBER_EXPORTS = {
    "AudioTranscriptionResult",
    "TranscriptionSegment",
    "load_whisper_model",
    "transcribe_audio_file",
}

__all__ = sorted(_SYNTHESIZER_EXPORTS | _SUMMARY_EXPORTS | _TRANSCRIBER_EXPORTS)


def __getattr__(name: str) -> Any:
    if name in _SYNTHESIZER_EXPORTS:
        return getattr(import_module("src.models.audio.synthesizer"), name)
    if name in _SUMMARY_EXPORTS:
        return getattr(import_module("src.models.audio.spoken_summary"), name)
    if name in _TRANSCRIBER_EXPORTS:
        return getattr(import_module("src.models.audio.transcriber"), name)
    raise AttributeError(f"module {__name__!r} has no attribute {name!r}")
