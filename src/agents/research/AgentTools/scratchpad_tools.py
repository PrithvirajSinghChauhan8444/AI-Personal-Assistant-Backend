"""Scratchpad and markdown report persistence tools for ResearchAgent."""

from __future__ import annotations

import re
import threading
from datetime import datetime
from pathlib import Path
from typing import Any, Dict, List, Optional

from src.agents.research.AgentTools.registry import register_research_tool

_DEFAULT_REPORTS_DIR = Path("workspace/artifacts/research_reports")


class ScratchpadStore:
    """Thread-safe working-memory store scoped by research turn or subagent ID."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._store: Dict[str, List[Dict[str, Any]]] = {}

    def clear(self, scope: str) -> str:
        with self._lock:
            self._store[scope] = []
        return f"Cleared research scratchpad for scope '{scope}'."

    def add(self, scope: str, key: str, note: str, sources: Optional[List[str]] = None) -> str:
        clean_note = (note or "").strip()
        if not clean_note:
            return "Error: 'note' is required when action='add'."
        entry = {
            "key": (key or "finding").strip(),
            "note": clean_note,
            "sources": [str(s).strip() for s in (sources or []) if str(s).strip()],
        }
        with self._lock:
            entries = self._store.setdefault(scope, [])
            entries.append(entry)
            total = len(entries)
        return f"Recorded note under '{entry['key']}' (total entries in '{scope}': {total})."

    def read(self, scope: str) -> str:
        with self._lock:
            entries = list(self._store.get(scope, []))
        if not entries:
            return f"Scratchpad '{scope}' is empty."
        lines: List[str] = [f"### Research Scratchpad ({scope}, {len(entries)} entries)"]
        for idx, item in enumerate(entries, start=1):
            lines.append(f"{idx}. **{item['key']}**: {item['note']}")
            if item["sources"]:
                lines.append("   Sources: " + ", ".join(item["sources"]))
        return "\n".join(lines)


_DEFAULT_SCRATCHPAD_STORE = ScratchpadStore()


def save_research_report_file(
    title: str,
    content: str,
    output_dir: Optional[str] = None,
) -> Path:
    """Saves a markdown research report inside workspace/artifacts/research_reports."""
    base_dir = Path(output_dir).expanduser() if output_dir else _DEFAULT_REPORTS_DIR
    base_dir.mkdir(parents=True, exist_ok=True)
    slug = re.sub(r"[^a-zA-Z0-9_-]+", "_", (title or "research_report").strip()).strip("_")[:60] or "research_report"
    stamp = datetime.now().strftime("%Y%m%d_%H%M%S")
    target = base_dir / f"research_{slug}_{stamp}.md"
    target.write_text(content, encoding="utf-8")
    return target


@register_research_tool(
    name="research_scratchpad",
    category="research",
    description="Stores, reads, or clears working research notes, verified facts, and source URLs during deep research.",
    risk="LOW",
    prompt_usage_tip="Use in deep/extra_deep research to record verified findings and open questions across search cycles.",
    parameters={
        "type": "object",
        "properties": {
            "action": {
                "type": "string",
                "enum": ["add", "read", "clear"],
                "description": "Operation to perform on the scratchpad (default: read)",
                "default": "read",
            },
            "scope_id": {
                "type": "string",
                "description": "Scratchpad scope identifier (default: default)",
                "default": "default",
            },
            "key": {
                "type": "string",
                "description": "Subtopic or section label for the note (used with action='add')",
            },
            "note": {
                "type": "string",
                "description": "Verified findings, facts, or open leads to store (used with action='add')",
            },
            "sources": {
                "type": "array",
                "items": {"type": "string"},
                "description": "Optional list of source URLs supporting the note",
            },
        },
        "required": ["action"],
    },
    execution_domain="python_local",
    required_capability="research:notes",
)
def research_scratchpad(
    action: str = "read",
    scope_id: str = "default",
    key: str = "",
    note: str = "",
    sources: Optional[List[str]] = None,
) -> str:
    """Manages working research notes in memory for the current research task."""
    clean_action = (action or "read").strip().lower()
    scope = (scope_id or "default").strip() or "default"
    if clean_action == "clear":
        return _DEFAULT_SCRATCHPAD_STORE.clear(scope)
    if clean_action == "add":
        return _DEFAULT_SCRATCHPAD_STORE.add(scope, key, note, sources)
    return _DEFAULT_SCRATCHPAD_STORE.read(scope)


@register_research_tool(
    name="research_save_report",
    category="research",
    description="Saves a compiled markdown research report with citations to workspace/artifacts/research_reports.",
    risk="LOW",
    prompt_usage_tip="Use at the end of deep or extra_deep research to persist the final markdown report.",
    parameters={
        "type": "object",
        "properties": {
            "title": {"type": "string", "description": "Report title or topic slug"},
            "content": {"type": "string", "description": "Full markdown report content including Sources"},
        },
        "required": ["title", "content"],
    },
    execution_domain="python_local",
    required_capability="research:report",
)
def research_save_report(title: str, content: str) -> str:
    """Persists a markdown research report to disk and returns the file path."""
    if not (content or "").strip():
        return "Error: report content must not be empty."
    saved_path = save_research_report_file(title=title, content=content)
    return f"Saved research report to {saved_path}"
