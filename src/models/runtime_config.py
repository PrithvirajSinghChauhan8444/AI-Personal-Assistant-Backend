"""Layer 7 runtime model configuration and thinking-option resolution."""

from __future__ import annotations

import json
import logging
import os
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Dict, List, Mapping, Optional

logger = logging.getLogger(__name__)

_DEFAULT_SYSTEM_CONFIG_PATH = "config/system.json"


@dataclass(frozen=True)
class ThinkingOptions:
    """Normalized thinking configuration for reasoning-capable LLM clients."""

    enabled: Optional[bool] = None
    include_thoughts: Optional[bool] = None
    budget: Optional[int] = None
    level: Optional[str] = None


def load_models_settings(config_path: str = _DEFAULT_SYSTEM_CONFIG_PATH) -> Dict[str, Any]:
    """Reads the 'models' section from system.json without importing higher layers."""
    path = Path(config_path)
    if not path.is_file():
        return {}
    try:
        payload = json.loads(path.read_text(encoding="utf-8"))
    except (json.JSONDecodeError, OSError) as exc:
        logger.warning("Failed to parse models config from %s: %s", config_path, exc)
        return {}
    models = payload.get("models")
    return models if isinstance(models, dict) else {}


def load_fallback_model_names(models_cfg: Optional[Mapping[str, Any]] = None) -> List[str]:
    """Extracts cleaned fallback model names from models configuration."""
    cfg = models_cfg if models_cfg is not None else load_models_settings()
    raw_fallbacks = cfg.get("fallback_models", [])
    if not isinstance(raw_fallbacks, list):
        return []
    names: List[str] = []
    for entry in raw_fallbacks:
        clean = str(entry).split(":")[-1].strip()
        if clean and clean not in names:
            names.append(clean)
    return names


def parse_thinking_kwargs(kwargs: Mapping[str, Any]) -> ThinkingOptions:
    """Normalizes explicit thinking kwargs (ThinkingOptions, dict, or flat keys)."""
    raw_thinking = kwargs.get("thinking")
    if isinstance(raw_thinking, ThinkingOptions):
        return raw_thinking

    nested = raw_thinking if isinstance(raw_thinking, Mapping) else {}
    enabled_raw = raw_thinking if isinstance(raw_thinking, bool) else nested.get("enabled")
    if "thinking_enabled" in kwargs:
        enabled_raw = kwargs["thinking_enabled"]

    include_raw = kwargs.get("include_thoughts", nested.get("include_thoughts"))
    budget_raw = kwargs.get("thinking_budget", nested.get("budget"))
    level_raw = kwargs.get("thinking_level", nested.get("level"))

    return ThinkingOptions(
        enabled=_parse_optional_bool(enabled_raw),
        include_thoughts=_parse_optional_bool(include_raw),
        budget=_parse_optional_int(budget_raw),
        level=_parse_optional_level(level_raw),
    )


def resolve_thinking_options(
    explicit: Optional[ThinkingOptions] = None,
    models_cfg: Optional[Mapping[str, Any]] = None,
) -> ThinkingOptions:
    """Resolves thinking options with precedence: explicit > env > system.json."""
    cfg = models_cfg if models_cfg is not None else load_models_settings()
    cfg_thinking = cfg.get("thinking")
    cfg_map = cfg_thinking if isinstance(cfg_thinking, Mapping) else {}
    exp = explicit or ThinkingOptions()

    enabled = _first_non_none(
        exp.enabled,
        _parse_optional_bool(os.environ.get("GEMINI_THINKING_ENABLED")),
        _parse_optional_bool(cfg_map.get("enabled")),
    )
    include_thoughts = _first_non_none(
        exp.include_thoughts,
        _parse_optional_bool(os.environ.get("GEMINI_INCLUDE_THOUGHTS")),
        _parse_optional_bool(cfg_map.get("include_thoughts")),
    )
    budget, level = _resolve_effort(exp, cfg_map)

    return ThinkingOptions(
        enabled=enabled,
        include_thoughts=include_thoughts,
        budget=budget,
        level=level,
    )


def _resolve_effort(exp: ThinkingOptions, cfg_map: Mapping[str, Any]) -> tuple[Optional[int], Optional[str]]:
    """Resolves mutually exclusive budget/level across explicit > env > system.json."""
    tiers = [
        (exp.budget, exp.level),
        (
            _parse_optional_int(os.environ.get("GEMINI_THINKING_BUDGET")),
            _parse_optional_level(os.environ.get("GEMINI_THINKING_LEVEL")),
        ),
        (
            _parse_optional_int(cfg_map.get("budget")),
            _parse_optional_level(cfg_map.get("level")),
        ),
    ]
    for budget, level in tiers:
        if budget is not None or level is not None:
            return budget, level
    return None, None


def _first_non_none(*values: Any) -> Any:
    for value in values:
        if value is not None:
            return value
    return None


def _parse_optional_bool(raw: Any) -> Optional[bool]:
    if raw is None or isinstance(raw, bool):
        return raw
    text = str(raw).strip().lower()
    if text in ("1", "true", "yes", "on"):
        return True
    if text in ("0", "false", "no", "off"):
        return False
    return None


def _parse_optional_int(raw: Any) -> Optional[int]:
    if raw is None or isinstance(raw, bool):
        return None
    if isinstance(raw, int):
        return raw
    text = str(raw).strip()
    if not text:
        return None
    try:
        return int(text)
    except ValueError:
        logger.warning("Invalid integer thinking budget ignored: %r", raw)
        return None


def _parse_optional_level(raw: Any) -> Optional[str]:
    if raw is None:
        return None
    text = str(raw).strip().upper()
    return text or None
