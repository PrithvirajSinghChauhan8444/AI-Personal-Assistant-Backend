"""Local neural text-to-speech engine using Kokoro ONNX and Piper TTS.

Reads runtime defaults from ``config/speech.json`` and resolves model binaries
from ``models/`` or ``reference/models/`` with deterministic cross-engine fallback.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import tempfile
import threading
import wave
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Any, Dict, List, Optional, Sequence, Tuple

_DEVANAGARI_RE = re.compile(r"[\u0900-\u097F]")
_SUPPORTED_ENGINES = ("kokoro", "piper")

_KOKORO_MODEL_FILENAME = "kokoro-v0_19.onnx"
_KOKORO_VOICES_FILENAME = "voices.bin"

_MODEL_LOCK = threading.Lock()
_KOKORO_CACHE: Dict[Tuple[str, str], Any] = {}
_PIPER_CACHE: Dict[Tuple[str, str], Any] = {}


@dataclass(frozen=True)
class SpeechConfig:
    """Resolved speech synthesis configuration matching ``config/speech.json``."""

    engine: str = "kokoro"
    speed: float = 1.0
    voice_kokoro: str = "am_michael"
    voice_piper: str = "en_US-lessac-medium.onnx"
    voice_piper_hi: str = "hi_IN-pratham-medium.onnx"
    voice_piper_en: str = "en_US-lessac-medium.onnx"
    sample_rate_hz: int = 24000
    speaker_id: Optional[int] = None
    models_dir: Optional[str] = None


@dataclass(frozen=True)
class SpeechSynthesisResult:
    """Structured result emitted by local TTS synthesis."""

    audio_path: str
    engine: str
    voice: str
    sample_rate_hz: int
    duration_seconds: float
    language: str
    played: bool
    fallback_used: bool
    spoken_text: str = ""

    def to_dict(self) -> Dict[str, Any]:
        return asdict(self)


def _find_repo_root() -> Path:
    """Walk up from this module to locate the repository root."""
    here = Path(__file__).resolve()
    for parent in here.parents:
        if (parent / "config" / "speech.json").exists() or (parent / "go.mod").exists():
            return parent
    return Path.cwd().resolve()


def _resolve_config_path(config_path: Optional[str | Path] = None) -> Path:
    if config_path:
        return Path(config_path).expanduser()
    env_override = os.environ.get("ME2_SPEECH_CONFIG", "").strip()
    if env_override:
        return Path(env_override).expanduser()
    return _find_repo_root() / "config" / "speech.json"


def load_speech_config(config_path: Optional[str | Path] = None) -> SpeechConfig:
    """Load speech synthesis settings from ``config/speech.json`` with safe defaults."""
    resolved = _resolve_config_path(config_path)
    raw: Dict[str, Any] = {}
    if resolved.exists():
        try:
            loaded = json.loads(resolved.read_text(encoding="utf-8"))
            if isinstance(loaded, dict):
                raw = loaded
        except (OSError, json.JSONDecodeError) as exc:
            raise RuntimeError(f"Failed to parse speech config at {resolved}: {exc}") from exc

    engine = str(raw.get("engine") or "kokoro").strip().lower()
    if engine not in _SUPPORTED_ENGINES:
        engine = "kokoro"

    raw_speed = raw.get("speed", raw.get("speed_neural", 1.0))
    try:
        speed = float(raw_speed)
    except (TypeError, ValueError):
        speed = 1.0
    if speed <= 0:
        speed = 1.0

    raw_speaker = raw.get("speaker_id", raw.get("speaker_id_piper"))
    speaker_id: Optional[int] = None
    if raw_speaker is not None and str(raw_speaker).strip() != "":
        try:
            speaker_id = int(raw_speaker)
        except (TypeError, ValueError):
            speaker_id = None

    raw_sr = raw.get("sample_rate_hz", 24000)
    try:
        sample_rate_hz = int(raw_sr)
    except (TypeError, ValueError):
        sample_rate_hz = 24000

    models_dir = raw.get("models_dir")
    models_dir_str = str(models_dir).strip() if models_dir else None

    return SpeechConfig(
        engine=engine,
        speed=speed,
        voice_kokoro=str(raw.get("voice_kokoro") or "am_michael").strip(),
        voice_piper=str(raw.get("voice_piper") or "en_US-lessac-medium.onnx").strip(),
        voice_piper_hi=str(raw.get("voice_piper_hi") or "hi_IN-pratham-medium.onnx").strip(),
        voice_piper_en=str(raw.get("voice_piper_en") or raw.get("voice_piper") or "en_US-lessac-medium.onnx").strip(),
        sample_rate_hz=sample_rate_hz,
        speaker_id=speaker_id,
        models_dir=models_dir_str,
    )


def _candidate_model_dirs(
    preferred_dir: Optional[str | Path] = None,
    config: Optional[SpeechConfig] = None,
) -> List[Path]:
    repo_root = _find_repo_root()
    candidates: List[Path] = []
    if preferred_dir:
        candidates.append(Path(preferred_dir).expanduser())
    env_dir = os.environ.get("ME2_TTS_MODELS_DIR", "").strip()
    if env_dir:
        candidates.append(Path(env_dir).expanduser())
    if config and config.models_dir:
        cfg_dir = Path(config.models_dir).expanduser()
        if not cfg_dir.is_absolute():
            cfg_dir = repo_root / cfg_dir
        candidates.append(cfg_dir)
    candidates.append(repo_root / "models")
    candidates.append(repo_root / "reference" / "models")

    deduped: List[Path] = []
    seen = set()
    for cand in candidates:
        key = str(cand.resolve()) if cand.exists() else str(cand)
        if key not in seen:
            seen.add(key)
            deduped.append(cand)
    return deduped


def resolve_models_dir(
    required_files: Sequence[str] = (),
    preferred_dir: Optional[str | Path] = None,
    config: Optional[SpeechConfig] = None,
) -> Path:
    """Locate the first directory containing all required TTS model files."""
    candidates = _candidate_model_dirs(preferred_dir=preferred_dir, config=config)
    for cand in candidates:
        if not cand.is_dir():
            continue
        if all((cand / filename).is_file() for filename in required_files):
            return cand

    searched = ", ".join(str(c) for c in candidates)
    needed = ", ".join(required_files) if required_files else "(any model directory)"
    raise FileNotFoundError(f"Could not locate {needed} in candidate model directories: {searched}")


def detect_language(text: str) -> str:
    """Detect Devanagari Hindi text vs default English."""
    return "hi" if _DEVANAGARI_RE.search(text) else "en"


def _normalize_kokoro_voice(voice: str) -> str:
    clean = voice.strip()
    if " (" in clean:
        clean = clean.split(" (", 1)[0].strip()
    return clean or "am_michael"


def _select_piper_voice(config: SpeechConfig, language: str, override_voice: Optional[str]) -> str:
    if override_voice and override_voice.strip().endswith(".onnx"):
        return override_voice.strip()
    if language == "hi":
        return config.voice_piper_hi or "hi_IN-pratham-medium.onnx"
    return config.voice_piper_en or config.voice_piper or "en_US-lessac-medium.onnx"


def _get_kokoro_instance(model_path: Path, voices_path: Path):
    from kokoro_onnx import Kokoro

    key = (str(model_path.resolve()), str(voices_path.resolve()))
    with _MODEL_LOCK:
        cached = _KOKORO_CACHE.get(key)
        if cached is None:
            cached = Kokoro(str(model_path), str(voices_path))
            _KOKORO_CACHE[key] = cached
        return cached


def _get_piper_instance(model_path: Path, config_path: Path):
    from piper.voice import PiperVoice

    key = (str(model_path.resolve()), str(config_path.resolve()))
    with _MODEL_LOCK:
        cached = _PIPER_CACHE.get(key)
        if cached is None:
            cached = PiperVoice.load(str(model_path), config_path=str(config_path))
            _PIPER_CACHE[key] = cached
        return cached


def _synthesize_kokoro(
    text: str,
    wav_path: Path,
    config: SpeechConfig,
    voice_override: Optional[str],
    speed: float,
    models_dir: Optional[str | Path],
) -> Tuple[str, int, float]:
    import soundfile as sf

    resolved_dir = resolve_models_dir(
        required_files=(_KOKORO_MODEL_FILENAME, _KOKORO_VOICES_FILENAME),
        preferred_dir=models_dir,
        config=config,
    )
    model_path = resolved_dir / _KOKORO_MODEL_FILENAME
    voices_path = resolved_dir / _KOKORO_VOICES_FILENAME

    kokoro = _get_kokoro_instance(model_path, voices_path)
    voice_name = _normalize_kokoro_voice(voice_override or config.voice_kokoro)
    available = set(kokoro.get_voices())
    if voice_name not in available:
        if config.voice_kokoro in available:
            voice_name = config.voice_kokoro
        else:
            raise ValueError(f"Unknown Kokoro voice {voice_name!r}; available: {sorted(available)}")

    samples, sample_rate = kokoro.create(text, voice=voice_name, speed=speed)
    wav_path.parent.mkdir(parents=True, exist_ok=True)
    sf.write(str(wav_path), samples, sample_rate)
    duration = round(len(samples) / float(sample_rate), 3) if sample_rate else 0.0
    return voice_name, int(sample_rate), duration


def _synthesize_piper(
    text: str,
    wav_path: Path,
    config: SpeechConfig,
    language: str,
    voice_override: Optional[str],
    speed: float,
    models_dir: Optional[str | Path],
) -> Tuple[str, int, float]:
    from piper.config import SynthesisConfig

    voice_name = _select_piper_voice(config, language, voice_override)
    voice_json = f"{voice_name}.json"

    resolved_dir = resolve_models_dir(
        required_files=(voice_name, voice_json),
        preferred_dir=models_dir,
        config=config,
    )
    model_path = resolved_dir / voice_name
    config_path = resolved_dir / voice_json

    piper_voice = _get_piper_instance(model_path, config_path)
    length_scale = 1.0 / speed if speed > 0 else 1.0
    syn_config = SynthesisConfig(speaker_id=config.speaker_id, length_scale=length_scale)

    chunks = list(piper_voice.synthesize(text, syn_config=syn_config))
    if not chunks:
        raise RuntimeError("Piper synthesis returned no audio chunks")

    wav_path.parent.mkdir(parents=True, exist_ok=True)
    total_frames = 0
    sample_rate = int(chunks[0].sample_rate)
    sample_width = int(chunks[0].sample_width)
    sample_channels = int(chunks[0].sample_channels)

    with wave.open(str(wav_path), "wb") as wav_file:
        wav_file.setnchannels(sample_channels)
        wav_file.setsampwidth(sample_width)
        wav_file.setframerate(sample_rate)
        for chunk in chunks:
            raw_bytes = chunk.audio_int16_bytes
            wav_file.writeframes(raw_bytes)
            if sample_width > 0 and sample_channels > 0:
                total_frames += len(raw_bytes) // (sample_width * sample_channels)

    duration = round(total_frames / float(sample_rate), 3) if sample_rate else 0.0
    return voice_name, sample_rate, duration


def play_wav_audio(file_path: str | Path) -> bool:
    """Play a WAV file via PulseAudio (``paplay``) or ALSA (``aplay``)."""
    path_str = str(file_path)
    for player in ("paplay", "aplay"):
        try:
            res = subprocess.run(
                [player, path_str],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                check=False,
            )
            if res.returncode == 0:
                return True
        except OSError:
            continue
    return False


def _allocate_wav_target(output_path: Optional[str | Path]) -> Tuple[Path, bool]:
    if output_path:
        target = Path(output_path).expanduser().resolve()
        return target, False
    fd, tmp_name = tempfile.mkstemp(prefix="me2_tts_", suffix=".wav")
    os.close(fd)
    return Path(tmp_name), True


def synthesize_speech(
    text: str,
    *,
    output_path: Optional[str | Path] = None,
    engine: Optional[str] = None,
    voice: Optional[str] = None,
    speed: Optional[float] = None,
    play: bool = False,
    config_path: Optional[str | Path] = None,
    models_dir: Optional[str | Path] = None,
    summarize: bool = False,
    user_prompt: str = "",
    channel: str = "",
) -> SpeechSynthesisResult:
    """Synthesize ``text`` to WAV using configured Kokoro/Piper engine with deterministic fallback."""
    clean_text = (text or "").strip()
    if not clean_text:
        raise ValueError("text to synthesize cannot be empty")

    if summarize:
        from src.models.audio.spoken_summary import prepare_spoken_response

        clean_text = prepare_spoken_response(
            clean_text,
            user_prompt=user_prompt,
            channel=channel,
            summarize=True,
        )
        if not clean_text:
            raise ValueError("text to synthesize cannot be empty")

    cfg = load_speech_config(config_path)
    chosen_engine = (engine or cfg.engine).strip().lower()
    if chosen_engine not in _SUPPORTED_ENGINES:
        raise ValueError(f"Unsupported TTS engine {chosen_engine!r}; expected one of {_SUPPORTED_ENGINES}")

    chosen_speed = float(speed) if speed is not None else cfg.speed
    if chosen_speed <= 0:
        raise ValueError(f"speed must be positive, got {chosen_speed}")

    language = detect_language(clean_text)

    # Voice override ending in .onnx implies Piper; otherwise Kokoro unless Piper explicitly chosen.
    if voice and voice.strip().endswith(".onnx") and not engine:
        chosen_engine = "piper"

    # Kokoro v0.19 does not support Devanagari Hindi; route automatically to Piper Hindi voice.
    fallback_used = False
    if chosen_engine == "kokoro" and language == "hi":
        chosen_engine = "piper"
        fallback_used = True

    wav_target, is_temp = _allocate_wav_target(output_path)
    errors: List[str] = []

    try:
        used_engine = chosen_engine
        used_voice = ""
        sample_rate = cfg.sample_rate_hz
        duration = 0.0

        attempts = [chosen_engine]
        if chosen_engine == "kokoro":
            attempts.append("piper")
        elif chosen_engine == "piper" and language != "hi":
            attempts.append("kokoro")

        succeeded = False
        for idx, attempt_engine in enumerate(attempts):
            try:
                if attempt_engine == "kokoro":
                    used_voice, sample_rate, duration = _synthesize_kokoro(
                        clean_text,
                        wav_target,
                        cfg,
                        voice if idx == 0 else None,
                        chosen_speed,
                        models_dir,
                    )
                else:
                    used_voice, sample_rate, duration = _synthesize_piper(
                        clean_text,
                        wav_target,
                        cfg,
                        language,
                        voice if idx == 0 else None,
                        chosen_speed,
                        models_dir,
                    )
                used_engine = attempt_engine
                if idx > 0:
                    fallback_used = True
                succeeded = True
                break
            except Exception as exc:
                errors.append(f"{attempt_engine}: {exc}")

        if not succeeded:
            raise RuntimeError("All TTS engines failed: " + "; ".join(errors))

        played = False
        if play:
            played = play_wav_audio(wav_target)

        reported_path = str(wav_target)
        if is_temp and play:
            # Remove ephemeral playback-only WAV once playback completes.
            if wav_target.exists():
                wav_target.unlink()
            reported_path = ""

        return SpeechSynthesisResult(
            audio_path=reported_path,
            engine=used_engine,
            voice=used_voice,
            sample_rate_hz=sample_rate,
            duration_seconds=duration,
            language=language,
            played=played,
            fallback_used=fallback_used,
            spoken_text=clean_text,
        )
    except Exception:
        if is_temp and wav_target.exists():
            try:
                wav_target.unlink()
            except OSError:
                pass
        raise


def list_available_voices(
    config_path: Optional[str | Path] = None,
    models_dir: Optional[str | Path] = None,
) -> Dict[str, Any]:
    """List installed Kokoro and Piper voice models along with active ``config/speech.json`` settings."""
    cfg = load_speech_config(config_path)
    kokoro_voices: List[str] = []
    piper_voices: List[str] = []

    try:
        k_dir = resolve_models_dir((_KOKORO_MODEL_FILENAME, _KOKORO_VOICES_FILENAME), preferred_dir=models_dir, config=cfg)
        kokoro = _get_kokoro_instance(k_dir / _KOKORO_MODEL_FILENAME, k_dir / _KOKORO_VOICES_FILENAME)
        kokoro_voices = sorted(kokoro.get_voices())
    except Exception:
        kokoro_voices = []

    for cand in _candidate_model_dirs(preferred_dir=models_dir, config=cfg):
        if not cand.is_dir():
            continue
        for entry in sorted(cand.glob("*.onnx")):
            if entry.name == _KOKORO_MODEL_FILENAME:
                continue
            if (cand / f"{entry.name}.json").is_file() and entry.name not in piper_voices:
                piper_voices.append(entry.name)

    return {
        "config": asdict(cfg),
        "kokoro_voices": kokoro_voices,
        "piper_voices": piper_voices,
    }


def main() -> None:
    parser = argparse.ArgumentParser(description="Synthesize speech locally using Kokoro ONNX or Piper TTS")
    parser.add_argument("text", nargs="?", help="Text to synthesize (or pass --stdin)")
    parser.add_argument("--stdin", action="store_true", help="Read text to synthesize from stdin")
    parser.add_argument("--engine", choices=_SUPPORTED_ENGINES, help="Override configured TTS engine")
    parser.add_argument("--voice", help="Override voice ID (Kokoro) or .onnx filename (Piper)")
    parser.add_argument("--speed", type=float, help="Override speech speed multiplier")
    parser.add_argument("--output", help="Write WAV output to this file path")
    parser.add_argument("--play", dest="play", action="store_true", default=False, help="Play generated audio")
    parser.add_argument("--no-play", dest="play", action="store_false", help="Do not play audio")
    parser.add_argument("--config", help="Path to speech.json config file")
    parser.add_argument("--models-dir", help="Directory containing ONNX voice models")
    parser.add_argument("--summarize", action="store_true", help="Condense long/structured text into a short proactive spoken briefing")
    parser.add_argument("--user-prompt", default="", help="Original user query for context-aware spoken summarization")
    parser.add_argument("--channel", default="", help="Client channel (tui, cli, telegram, web) for location awareness")
    parser.add_argument("--list-voices", action="store_true", help="List available voices and exit")
    parser.add_argument("--json", action="store_true", help="Emit JSON result")
    args = parser.parse_args()

    try:
        if args.list_voices:
            info = list_available_voices(config_path=args.config, models_dir=args.models_dir)
            print(json.dumps(info, indent=2))
            return

        text = sys.stdin.read() if args.stdin else (args.text or "")
        result = synthesize_speech(
            text,
            output_path=args.output,
            engine=args.engine,
            voice=args.voice,
            speed=args.speed,
            play=args.play,
            config_path=args.config,
            models_dir=args.models_dir,
            summarize=args.summarize,
            user_prompt=args.user_prompt,
            channel=args.channel,
        )
        if args.json:
            print(json.dumps(result.to_dict(), indent=2))
        else:
            print(result.audio_path or f"Spoke via {result.engine} ({result.voice})")
    except Exception as exc:
        sys.stderr.write(f"TTS error: {exc}\n")
        sys.exit(1)


if __name__ == "__main__":
    main()
