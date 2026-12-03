"""Distills verbose or structured assistant output into concise, proactive spoken responses.

Used by local neural TTS (Kokoro / Piper) when auto-speaking assistant turns so
tables, search lists, code blocks, and long reports are summarized into 2-4
natural spoken sentences with screen/artifact awareness and a helpful next step.
"""

from __future__ import annotations

import asyncio
import json
import os
import re
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple

_TABLE_LINE_RE = re.compile(r"^\s*\|.+\|\s*$")
_TABLE_SEP_RE = re.compile(r"^\s*\|[\s:\-|]+\|\s*$")
_FENCED_CODE_RE = re.compile(r"```.*?```", re.DOTALL)
_LIST_LINE_RE = re.compile(r"^\s*(?:[-*+]|\d+\.)\s+")
_MARKDOWN_LINK_RE = re.compile(r"\[([^\]]+)\]\([^)]+\)")
_URL_RE = re.compile(r"https?://\S+")
_EMAIL_IN_PARENS_RE = re.compile(r"\s*\([^()\s]+@[^()\s]+\)")
_HEADING_RE = re.compile(r"^\s{0,3}#{1,6}\s+", re.MULTILINE)
_QUOTE_RE = re.compile(r"^\s{0,3}>\s?", re.MULTILINE)
_WHITESPACE_RE = re.compile(r"\s+")

_SHORT_PLAIN_CHAR_LIMIT = 220
_DEFAULT_LLM_TIMEOUT_SECONDS = 8.0


def _find_repo_root() -> Path:
    here = Path(__file__).resolve()
    for parent in here.parents:
        if (parent / "config" / "speech.json").exists() or (parent / "go.mod").exists():
            return parent
    return Path.cwd().resolve()


def _load_env_if_needed() -> None:
    if os.environ.get("GEMINI_API_KEY") or os.environ.get("GOOGLE_API_KEY"):
        return
    try:
        from dotenv import load_dotenv
    except ImportError:
        return
    root = _find_repo_root()
    for candidate in (root / ".env", root / "config" / ".env"):
        if candidate.is_file():
            load_dotenv(candidate)
            break


def _location_phrase(channel: str) -> str:
    ch = (channel or "").strip().lower()
    if ch in ("tui", "cli", "web"):
        return "You can read the full details on your screen."
    if ch == "telegram":
        return "You can read the full details in the message above."
    return "The complete details are in the written response."


def needs_spoken_condensation(text: str, threshold_chars: int = _SHORT_PLAIN_CHAR_LIMIT) -> bool:
    """Return True if text is long or contains tables, lists, code, or URLs unsuitable for verbatim TTS."""
    clean = (text or "").strip()
    if not clean:
        return False
    if len(clean) > threshold_chars:
        return True
    if "```" in clean or _URL_RE.search(clean):
        return True
    lines = clean.splitlines()
    if any(_TABLE_LINE_RE.match(line) for line in lines):
        return True
    list_count = sum(1 for line in lines if _LIST_LINE_RE.match(line))
    return list_count >= 3


def strip_markdown_for_speech(text: str) -> str:
    """Strip markdown syntax, URLs, and code fences cleanly for plain speech."""
    clean = (text or "").strip()
    if not clean:
        return ""
    clean = _FENCED_CODE_RE.sub(" ", clean)
    clean = _MARKDOWN_LINK_RE.sub(r"\1", clean)
    clean = _URL_RE.sub("", clean)
    clean = _EMAIL_IN_PARENS_RE.sub("", clean)
    clean = _HEADING_RE.sub("", clean)
    clean = _QUOTE_RE.sub("", clean)
    clean = re.sub(r"^\s*[-*+]\s+", "", clean, flags=re.MULTILINE)
    for token in ("`", "**", "__", "~~", "*"):
        clean = clean.replace(token, "")
    return _WHITESPACE_RE.sub(" ", clean).strip()


def _summarize_markdown_tables(text: str) -> Tuple[str, int]:
    """Replace Markdown tables with a concise count + top row labels so cells aren't read verbatim."""
    lines = text.splitlines()
    out_lines: List[str] = []
    table_rows_total = 0
    idx = 0

    while idx < len(lines):
        if _TABLE_LINE_RE.match(lines[idx]):
            block: List[str] = []
            while idx < len(lines) and _TABLE_LINE_RE.match(lines[idx]):
                block.append(lines[idx])
                idx += 1

            data_labels: List[str] = []
            header_seen = False
            for raw_row in block:
                if _TABLE_SEP_RE.match(raw_row):
                    header_seen = True
                    continue
                if not header_seen and len(block) >= 2 and _TABLE_SEP_RE.match(block[1]):
                    # Skip the header row
                    continue
                cells = [c.strip() for c in raw_row.strip().strip("|").split("|")]
                first_non_empty = next((c for c in cells if c), "")
                if first_non_empty:
                    data_labels.append(first_non_empty)

            if data_labels:
                table_rows_total += len(data_labels)
                preview = ", ".join(data_labels[:3])
                if len(data_labels) > 3:
                    out_lines.append(f"Key items include {preview}, and {len(data_labels) - 3} more.")
                else:
                    out_lines.append(f"Items include {preview}.")
            continue

        out_lines.append(lines[idx])
        idx += 1

    return "\n".join(out_lines), table_rows_total


def deterministic_speech_condense(
    raw_text: str,
    *,
    user_prompt: str = "",
    channel: str = "",
    max_chars: int = 200,
) -> str:
    """Fast, offline fallback that strips tables/code and keeps 1-2 crisp sentences + screen cue."""
    del user_prompt  # Reserved for signature parity with LLM distiller.
    had_code = "```" in raw_text
    without_tables, table_rows = _summarize_markdown_tables(raw_text)
    cleaned = strip_markdown_for_speech(without_tables)
    if not cleaned:
        return _location_phrase(channel)

    condensed = table_rows > 0 or had_code or len(cleaned) > max_chars
    loc = _location_phrase(channel)
    budget = max(80, max_chars - (len(loc) + 1 if condensed else 0))

    sentences = re.split(r"(?<=[.!?])\s+", cleaned)
    chosen: List[str] = []
    total_len = 0
    for sent in sentences:
        sent = sent.strip()
        if not sent:
            continue
        if chosen and total_len + len(sent) + 1 > budget:
            condensed = True
            break
        if not chosen and len(sent) > budget:
            cut = sent[:budget].rsplit(" ", 1)[0].rstrip(",;:")
            chosen.append((cut or sent[:budget]) + ".")
            condensed = True
            break
        chosen.append(sent)
        total_len += len(sent) + 1
        if len(chosen) >= 2:
            if len(sentences) > 2:
                condensed = True
            break

    summary = " ".join(chosen).strip()
    if condensed:
        if loc.lower() not in summary.lower() and "on your screen" not in summary.lower():
            summary = f"{summary} {loc}".strip()
    return summary


def _resolve_fast_model_id() -> str:
    root = _find_repo_root()
    sys_cfg_path = root / "config" / "system.json"
    if sys_cfg_path.is_file():
        try:
            sys_cfg = json.loads(sys_cfg_path.read_text(encoding="utf-8"))
            models_cfg = sys_cfg.get("models", {})
            for key in ("default_model", "active_model"):
                val = str(models_cfg.get(key) or "").strip()
                if val:
                    return val
        except (OSError, json.JSONDecodeError):
            pass
    return "google:gemini-3.5-flash-lite"


def _build_distiller_system_prompt(channel: str) -> str:
    persona_block = ""
    try:
        from src.agents.personas import build_persona_prompt_section
        persona_block = build_persona_prompt_section()
    except Exception:
        persona_block = ""

    where_hint = _location_phrase(channel)
    base = (
        "You convert a full written assistant response into a brief, natural spoken voice briefing.\n"
        "Strict rules:\n"
        "1. Keep it SHORT: 2 to 4 crisp spoken sentences, ~25 to 60 words total.\n"
        "2. Summarize only the key takeaway and highest-value items (counts, key names, deadlines, errors, or findings). "
        "NEVER read Markdown tables row-by-row, raw URLs, email addresses, IDs, or long lists.\n"
        f"3. Awareness: Briefly let the user know what was checked/done and that the full result is available to read ({where_hint}). "
        "If a file or artifact path was saved, mention it naturally.\n"
        "4. Proactive next step: End with one concrete, helpful follow-up suggestion or offer relevant to the result.\n"
        "5. Output plain spoken words only — no markdown, no asterisks, no bullet points, no emojis."
    )
    if persona_block:
        return f"{base}\n\n{persona_block}"
    return base


async def _distill_async(
    raw_text: str,
    *,
    user_prompt: str,
    channel: str,
    model_id: Optional[str],
    timeout_seconds: float,
) -> str:
    from src.models.factory import ModelFactory

    chosen_model = model_id or _resolve_fast_model_id()
    client = ModelFactory.get_client(chosen_model, temperature=0.25)

    sys_prompt = _build_distiller_system_prompt(channel)
    user_msg = (
        f"User asked: {user_prompt.strip() or '(not provided)'}\n"
        f"Channel: {channel or 'desktop'}\n\n"
        f"Full written response:\n{raw_text[:6000]}"
    )

    async def _collect() -> str:
        chunks: List[str] = []
        async for chunk in client.stream_chat(
            system_prompt=sys_prompt,
            messages=[{"role": "user", "content": user_msg}],
        ):
            if getattr(chunk, "text_delta", None):
                chunks.append(chunk.text_delta)
        return "".join(chunks).strip()

    raw_spoken = await asyncio.wait_for(_collect(), timeout=timeout_seconds)
    return strip_markdown_for_speech(raw_spoken)


def prepare_spoken_response(
    raw_text: str,
    *,
    user_prompt: str = "",
    channel: str = "",
    summarize: bool = True,
    model_id: Optional[str] = None,
    timeout_seconds: float = _DEFAULT_LLM_TIMEOUT_SECONDS,
) -> str:
    """Return a concise, natural spoken version of ``raw_text`` suitable for TTS."""
    clean_input = (raw_text or "").strip()
    if not clean_input:
        return ""

    if not summarize or not needs_spoken_condensation(clean_input):
        return strip_markdown_for_speech(clean_input)

    if os.environ.get("ME2_DISABLE_SPEECH_LLM", "").strip() == "1":
        return deterministic_speech_condense(clean_input, user_prompt=user_prompt, channel=channel)

    _load_env_if_needed()
    try:
        spoken = asyncio.run(
            _distill_async(
                clean_input,
                user_prompt=user_prompt,
                channel=channel,
                model_id=model_id,
                timeout_seconds=timeout_seconds,
            )
        )
        if spoken:
            return spoken
    except Exception:
        pass

    return deterministic_speech_condense(clean_input, user_prompt=user_prompt, channel=channel)
