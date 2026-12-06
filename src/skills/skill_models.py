"""Data models for cross-platform SKILL.md agent skills."""

from __future__ import annotations

from dataclasses import dataclass, field
from pathlib import Path
from typing import Any, Dict, List


@dataclass
class SkillMetadata:
    """Lightweight skill index entry used for progressive disclosure."""

    name: str
    description: str
    skill_file: Path
    base_dir: Path
    source: str = "local"
    workers: List[str] = field(default_factory=list)
    tags: List[str] = field(default_factory=list)
    allowed_tools: List[str] = field(default_factory=list)
    extra: Dict[str, Any] = field(default_factory=dict)

    def matches_worker(self, agent_name: str) -> bool:
        """Returns True if this skill applies to the given worker agent."""
        if not self.workers:
            return True
        normalized = agent_name.strip().lower()
        return any(w.strip().lower() in (normalized, "*", "all") for w in self.workers)


@dataclass
class SkillDocument:
    """Full loaded skill including Markdown body and supporting resource paths."""

    metadata: SkillMetadata
    instructions: str
    scripts: List[str] = field(default_factory=list)
    references: List[str] = field(default_factory=list)
    assets: List[str] = field(default_factory=list)
