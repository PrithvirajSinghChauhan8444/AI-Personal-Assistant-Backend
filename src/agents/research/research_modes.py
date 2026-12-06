"""Research mode definitions, budgets, and intent resolution for ResearchAgent.

Supports four progressive research tiers:
- ``quick``: Fast single-query lookup or fact-check (auto-detected).
- ``standard``: Balanced multi-source verification and synthesis (auto-detected).
- ``deep``: Iterative multi-hop research with scratchpad and saved report (auto-detected).
- ``extra_deep``: Multi-agent Research Council fan-out with explicit user command/params only.
"""

from __future__ import annotations

import re
from dataclasses import dataclass, field
from enum import Enum
from typing import Any, Dict, List, Optional, Tuple


class ResearchMode(str, Enum):
    """Supported research depth modes."""

    QUICK = "quick"
    STANDARD = "standard"
    DEEP = "deep"
    EXTRA_DEEP = "extra_deep"


@dataclass(frozen=True)
class ResearchModeConfig:
    """Execution budgets and behavior flags for a research mode."""

    mode: ResearchMode
    max_iterations: int
    max_messages_window: int
    save_report: bool
    require_scratchpad: bool
    description: str


RESEARCH_MODE_CONFIGS: Dict[ResearchMode, ResearchModeConfig] = {
    ResearchMode.QUICK: ResearchModeConfig(
        mode=ResearchMode.QUICK,
        max_iterations=4,
        max_messages_window=16,
        save_report=False,
        require_scratchpad=False,
        description="Fast single-query lookup, fact check, or brief overview.",
    ),
    ResearchMode.STANDARD: ResearchModeConfig(
        mode=ResearchMode.STANDARD,
        max_iterations=8,
        max_messages_window=24,
        save_report=False,
        require_scratchpad=False,
        description="Balanced multi-source search, cross-check, and structured answer.",
    ),
    ResearchMode.DEEP: ResearchModeConfig(
        mode=ResearchMode.DEEP,
        max_iterations=18,
        max_messages_window=40,
        save_report=True,
        require_scratchpad=True,
        description="Iterative multi-hop research with scratchpad tracking and saved report.",
    ),
    ResearchMode.EXTRA_DEEP: ResearchModeConfig(
        mode=ResearchMode.EXTRA_DEEP,
        max_iterations=20,
        max_messages_window=40,
        save_report=True,
        require_scratchpad=True,
        description="Multi-agent Research Council fan-out across distinct lenses with time budget.",
    ),
}

DEFAULT_EXTRA_DEEP_AGENTS = 3
MIN_EXTRA_DEEP_AGENTS = 2
MAX_EXTRA_DEEP_AGENTS = 6
DEFAULT_EXTRA_DEEP_TIME_MINUTES = 5
MIN_EXTRA_DEEP_TIME_MINUTES = 2
MAX_EXTRA_DEEP_TIME_MINUTES = 20

_EXTRA_DEEP_COMMANDS = ("/extra-deep", "/extra_deep", "/extreme", "/council")
_BASIC_COMMAND_MAP: Dict[str, ResearchMode] = {
    "/quick": ResearchMode.QUICK,
    "/standard": ResearchMode.STANDARD,
    "/deep": ResearchMode.DEEP,
}

_DEEP_SIGNALS = (
    "deep research",
    "deep dive",
    "comprehensive",
    "exhaustive",
    "in-depth",
    "in depth",
    "literature review",
    "full report",
    "research report",
    "compare in detail",
    "detailed comparison",
    "market analysis",
    "state of the art",
    "architecture review",
    "pros and cons of",
    "multi-faceted",
    "thorough analysis",
)

_QUICK_SIGNALS = (
    "what is ",
    "who is ",
    "when did ",
    "where is ",
    "how much ",
    "how many ",
    "define ",
    "meaning of ",
    "quick lookup",
    "briefly ",
    "weather ",
    "price of ",
    "latest version of ",
    "release date ",
)


@dataclass
class ExtraDeepParams:
    """Parameters governing an extra_deep Research Council run."""

    num_agents: int = DEFAULT_EXTRA_DEEP_AGENTS
    time_budget_minutes: int = DEFAULT_EXTRA_DEEP_TIME_MINUTES
    lenses: List[str] = field(default_factory=list)
    has_explicit_params: bool = False


def get_mode_config(mode: ResearchMode) -> ResearchModeConfig:
    """Returns the execution configuration for the given ResearchMode."""
    return RESEARCH_MODE_CONFIGS[mode]


def classify_basic_research_mode(prompt: str) -> ResearchMode:
    """Classifies a prompt into quick, standard, or deep without extra LLM calls.

    Never returns ``extra_deep``; extra_deep requires an explicit command or metadata flag.
    """
    text = (prompt or "").strip().lower()
    if not text:
        return ResearchMode.STANDARD

    if any(sig in text for sig in _DEEP_SIGNALS):
        return ResearchMode.DEEP

    word_count = len(text.split())
    question_marks = text.count("?")

    if word_count <= 14 and question_marks <= 1 and any(text.startswith(sig) or sig in text for sig in _QUICK_SIGNALS):
        return ResearchMode.QUICK

    if word_count <= 9 and question_marks <= 1 and " and " not in text and " vs " not in text:
        return ResearchMode.QUICK

    if word_count >= 35 or question_marks >= 3:
        return ResearchMode.DEEP

    return ResearchMode.STANDARD


def _clamp_int(val: Any, minimum: int, maximum: int, default: int) -> int:
    try:
        parsed = int(val)
    except (TypeError, ValueError):
        return default
    return max(minimum, min(maximum, parsed))


def _extract_extra_deep_flags(text: str, metadata: Dict[str, Any]) -> Tuple[str, ExtraDeepParams]:
    """Extracts inline flags (--agents N, --time M, --lenses a,b,c) and metadata params."""
    remaining = text
    has_explicit = bool(metadata.get("confirmed"))

    num_agents = DEFAULT_EXTRA_DEEP_AGENTS
    if "num_agents" in metadata:
        num_agents = _clamp_int(metadata["num_agents"], MIN_EXTRA_DEEP_AGENTS, MAX_EXTRA_DEEP_AGENTS, DEFAULT_EXTRA_DEEP_AGENTS)
        has_explicit = True

    time_budget = DEFAULT_EXTRA_DEEP_TIME_MINUTES
    if "time_budget_minutes" in metadata:
        time_budget = _clamp_int(
            metadata["time_budget_minutes"],
            MIN_EXTRA_DEEP_TIME_MINUTES,
            MAX_EXTRA_DEEP_TIME_MINUTES,
            DEFAULT_EXTRA_DEEP_TIME_MINUTES,
        )
        has_explicit = True

    lenses: List[str] = []
    raw_lenses = metadata.get("lenses")
    if isinstance(raw_lenses, list) and raw_lenses:
        lenses = [str(item).strip() for item in raw_lenses if str(item).strip()]
        has_explicit = True
    elif isinstance(raw_lenses, str) and raw_lenses.strip():
        lenses = [part.strip() for part in raw_lenses.split(",") if part.strip()]
        has_explicit = True

    agents_match = re.search(r"(?:^|\s)--agents\s+(\d+)", remaining, flags=re.IGNORECASE)
    if agents_match:
        num_agents = _clamp_int(agents_match.group(1), MIN_EXTRA_DEEP_AGENTS, MAX_EXTRA_DEEP_AGENTS, DEFAULT_EXTRA_DEEP_AGENTS)
        remaining = remaining[:agents_match.start()] + remaining[agents_match.end():]
        has_explicit = True

    time_match = re.search(r"(?:^|\s)--time\s+(\d+)", remaining, flags=re.IGNORECASE)
    if time_match:
        time_budget = _clamp_int(time_match.group(1), MIN_EXTRA_DEEP_TIME_MINUTES, MAX_EXTRA_DEEP_TIME_MINUTES, DEFAULT_EXTRA_DEEP_TIME_MINUTES)
        remaining = remaining[:time_match.start()] + remaining[time_match.end():]
        has_explicit = True

    lenses_match = re.search(r'(?:^|\s)--lenses\s+"([^"]+)"|(?:^|\s)--lenses\s+(\S+)', remaining, flags=re.IGNORECASE)
    if lenses_match:
        raw_val = lenses_match.group(1) or lenses_match.group(2) or ""
        parsed_lenses = [part.strip() for part in raw_val.split(",") if part.strip()]
        if parsed_lenses:
            lenses = parsed_lenses
            has_explicit = True
        remaining = remaining[:lenses_match.start()] + remaining[lenses_match.end():]

    return remaining.strip(), ExtraDeepParams(
        num_agents=num_agents,
        time_budget_minutes=time_budget,
        lenses=lenses,
        has_explicit_params=has_explicit,
    )


def resolve_research_mode(
    prompt: str,
    metadata: Optional[Dict[str, Any]] = None,
) -> Tuple[ResearchMode, str, ExtraDeepParams]:
    """Resolves research mode, cleaned prompt, and extra_deep parameters.

    Priority:
    1. Explicit command prefix in prompt (e.g. ``/extra-deep``, ``/deep``, ``/standard``, ``/quick``).
    2. Explicit ``metadata["research_mode"]``.
    3. Deterministic auto-detection among basic modes (``quick``, ``standard``, ``deep``).
    """
    meta = dict(metadata or {})
    cleaned = (prompt or "").strip()
    lower = cleaned.lower()

    for cmd in _EXTRA_DEEP_COMMANDS:
        if lower == cmd or lower.startswith(cmd + " "):
            stripped = cleaned[len(cmd):].strip()
            topic, params = _extract_extra_deep_flags(stripped, meta)
            return ResearchMode.EXTRA_DEEP, topic, params

    for cmd, mode in _BASIC_COMMAND_MAP.items():
        if lower == cmd or lower.startswith(cmd + " "):
            stripped = cleaned[len(cmd):].strip()
            return mode, stripped, ExtraDeepParams()

    raw_mode = str(meta.get("research_mode", "")).strip().lower()
    if raw_mode:
        aliases = {
            "quick": ResearchMode.QUICK,
            "small": ResearchMode.QUICK,
            "normal": ResearchMode.STANDARD,
            "standard": ResearchMode.STANDARD,
            "deep": ResearchMode.DEEP,
            "extra_deep": ResearchMode.EXTRA_DEEP,
            "extra-deep": ResearchMode.EXTRA_DEEP,
            "extreme": ResearchMode.EXTRA_DEEP,
            "council": ResearchMode.EXTRA_DEEP,
        }
        if raw_mode in aliases:
            resolved = aliases[raw_mode]
            if resolved == ResearchMode.EXTRA_DEEP:
                topic, params = _extract_extra_deep_flags(cleaned, meta)
                return resolved, topic, params
            return resolved, cleaned, ExtraDeepParams()

    return classify_basic_research_mode(cleaned), cleaned, ExtraDeepParams()
