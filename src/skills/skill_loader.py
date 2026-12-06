"""Cross-platform SKILL.md discovery, parsing, and progressive-disclosure loader."""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path
from typing import Any, Dict, List, Optional, Sequence, Tuple

import yaml

from src.skills.skill_models import SkillDocument, SkillMetadata

_PROJECT_ROOT = Path(__file__).resolve().parent.parent.parent
_DEFAULT_CONFIG_PATH = _PROJECT_ROOT / "config" / "skills.json"
_FRONTMATTER_RE = re.compile(r"^\s*---\s*\r?\n(.*?)\r?\n---\s*(?:\r?\n|$)(.*)$", re.DOTALL)

CLAUDE_TOOL_SHIM = (
    "Cross-Platform Tool Mapping (for external/Claude Code skills):\n"
    "- `Bash` -> `sys_exec` or `sys_exec_python`\n"
    "- `Read` -> `fs_read` | `Write` / `Edit` -> `fs_write`\n"
    "- `Grep` -> `fs_ripgrep` | `Glob` -> `fs_list`\n"
    "- `WebFetch` -> `net_fetch` | `WebSearch` -> `net_search`"
)


def _coerce_str_list(value: Any) -> List[str]:
    """Normalizes a string, comma-separated string, or list into a list of strings."""
    if value is None:
        return []
    if isinstance(value, str):
        return [item.strip() for item in value.split(",") if item.strip()]
    if isinstance(value, (list, tuple, set)):
        return [str(item).strip() for item in value if str(item).strip()]
    return []


def _parse_frontmatter(raw_text: str) -> Tuple[Dict[str, Any], str]:
    """Splits YAML frontmatter from Markdown body with tolerant fallback."""
    match = _FRONTMATTER_RE.match(raw_text)
    if not match:
        return {}, raw_text.strip()

    yaml_block, body = match.group(1), match.group(2).strip()
    try:
        parsed = yaml.safe_load(yaml_block)
        if isinstance(parsed, dict):
            return parsed, body
    except Exception:
        pass

    # Fallback key: value parser for non-strict frontmatter (e.g. unquoted colons)
    fallback: Dict[str, Any] = {}
    for line in yaml_block.splitlines():
        if ":" in line and not line.lstrip().startswith(("#", "-")):
            key, val = line.split(":", 1)
            fallback[key.strip()] = val.strip().strip('"').strip("'")
    return fallback, body


def _list_subfiles(base_dir: Path, subdir: str) -> List[str]:
    """Returns sorted relative file paths under base_dir/subdir."""
    target = base_dir / subdir
    if not target.is_dir():
        return []
    files: List[str] = []
    for path in sorted(target.rglob("*")):
        if path.is_file() and not path.name.startswith("."):
            files.append(str(path.relative_to(base_dir)))
    return files


def _get_workspace_dir() -> Path:
    """Resolves workspace_dir from config/system.json with a safe relative fallback."""
    sys_cfg_path = _PROJECT_ROOT / "config" / "system.json"
    if sys_cfg_path.is_file():
        try:
            data = json.loads(sys_cfg_path.read_text(encoding="utf-8"))
            raw_ws = str(data.get("workspace_dir") or "").strip()
            if raw_ws:
                p = Path(raw_ws).expanduser()
                return p if p.is_absolute() else (_PROJECT_ROOT / p).resolve()
        except (OSError, json.JSONDecodeError) as err:
            sys.stderr.write(f"[skills] Warning: could not load {target}: {err}\n")
    return (_PROJECT_ROOT / "workspace").resolve()


def _classify_source(root: Path, workspace_dir: Path) -> str:
    """Returns a non-leaking source label for a skill search root."""
    resolved = root.resolve()
    if resolved == (workspace_dir / "skills").resolve():
        return "workspace"
    if resolved == (_PROJECT_ROOT / "skills").resolve():
        return "local"
    parts = [p.lower() for p in resolved.parts]
    if ".claude" in parts:
        return "claude"
    if ".agents" in parts:
        return "agents"
    return "external"


def _format_portable_dir(path: Path, workspace_dir: Path) -> str:
    """Formats a skill directory without leaking the local OS username or host root."""
    resolved = path.resolve()
    for base, prefix in ((workspace_dir, "workspace"), (_PROJECT_ROOT, "repo")):
        try:
            rel = resolved.relative_to(base.resolve())
            return f"<{prefix}>/{rel.as_posix()}"
        except ValueError:
            pass
    try:
        rel_home = resolved.relative_to(Path.home().resolve())
        return f"~/{rel_home.as_posix()}"
    except ValueError:
        return resolved.name


def load_skills_config(config_path: Optional[Path] = None) -> Dict[str, Any]:
    """Loads config/skills.json with safe defaults."""
    defaults: Dict[str, Any] = {
        "search_paths": ["{workspace_dir}/skills", "skills", "~/.claude/skills", "~/.agents/skills"],
        "disabled": [],
        "enabled": None,
        "inject_into_manager": True,
        "inject_into_workers": True,
        "max_index_skills": 40,
    }
    target = config_path or _DEFAULT_CONFIG_PATH
    if target.is_file():
        try:
            data = json.loads(target.read_text(encoding="utf-8"))
            if isinstance(data, dict):
                defaults.update(data)
        except (OSError, json.JSONDecodeError) as err:
            sys.stderr.write(f"[skills] Warning: could not load {target}: {err}\n")
    return defaults


class SkillLoader:
    """Discovers and lazy-loads SKILL.md files from local and external directories."""

    def __init__(
        self,
        search_paths: Optional[Sequence[str | Path]] = None,
        config_path: Optional[Path] = None,
    ) -> None:
        self.config = load_skills_config(config_path)
        self.workspace_dir = _get_workspace_dir()
        raw_paths = search_paths if search_paths is not None else self.config.get("search_paths", [])
        self.search_paths: List[Path] = [self._resolve_path(p, self.workspace_dir) for p in raw_paths]
        self.disabled = {str(s).strip().lower() for s in (self.config.get("disabled") or [])}
        enabled_raw = self.config.get("enabled")
        self.enabled: Optional[set[str]] = (
            {str(s).strip().lower() for s in enabled_raw}
            if isinstance(enabled_raw, list)
            else None
        )
        self._index: Dict[str, SkillMetadata] = {}
        self.refresh()

    @staticmethod
    def _resolve_path(raw_path: str | Path, workspace_dir: Optional[Path] = None) -> Path:
        raw_str = str(raw_path)
        if "{workspace_dir}" in raw_str:
            ws = workspace_dir or _get_workspace_dir()
            raw_str = raw_str.replace("{workspace_dir}", str(ws))
        expanded = Path(raw_str).expanduser()
        if expanded.is_absolute():
            return expanded
        return (_PROJECT_ROOT / expanded).resolve()

    def refresh(self) -> None:
        """Scans configured search_paths and rebuilds the lightweight skill index."""
        index: Dict[str, SkillMetadata] = {}
        for root in self.search_paths:
            if not root.is_dir():
                continue
            source_label = _classify_source(root, self.workspace_dir)
            for skill_file in sorted(root.glob("*/SKILL.md")):
                meta = self._read_metadata(skill_file, source=source_label)
                if not meta:
                    continue
                if meta.name in self.disabled:
                    continue
                if self.enabled is not None and meta.name not in self.enabled:
                    continue
                # Earlier search_paths take precedence so local skills override external ones.
                if meta.name not in index:
                    index[meta.name] = meta
        self._index = index

    @staticmethod
    def _read_metadata(skill_file: Path, source: str) -> Optional[SkillMetadata]:
        try:
            raw = skill_file.read_text(encoding="utf-8", errors="ignore")
        except OSError:
            return None

        frontmatter, body = _parse_frontmatter(raw)
        raw_name = str(frontmatter.get("name") or skill_file.parent.name).strip().lower()
        if not raw_name:
            return None

        description = str(frontmatter.get("description") or "").strip()
        if not description:
            # Derive first non-heading line if description is omitted
            for line in body.splitlines():
                stripped = line.strip()
                if stripped and not stripped.startswith("#"):
                    description = stripped[:200]
                    break
        if not description:
            description = f"Skill loaded from {skill_file.parent.name}."

        workers = _coerce_str_list(frontmatter.get("workers") or frontmatter.get("worker"))
        tags = _coerce_str_list(frontmatter.get("tags"))
        allowed_tools = _coerce_str_list(
            frontmatter.get("allowed-tools") or frontmatter.get("allowed_tools")
        )

        known_keys = {"name", "description", "workers", "worker", "tags", "allowed-tools", "allowed_tools"}
        extra = {k: v for k, v in frontmatter.items() if k not in known_keys}

        return SkillMetadata(
            name=raw_name,
            description=description,
            skill_file=skill_file,
            base_dir=skill_file.parent,
            source=source,
            workers=workers,
            tags=tags,
            allowed_tools=allowed_tools,
            extra=extra,
        )

    def list_skills(self, agent_name: Optional[str] = None, query: str = "") -> List[SkillMetadata]:
        """Returns matching skill metadata entries filtered by optional worker and query."""
        q = query.strip().lower()
        results: List[SkillMetadata] = []
        for meta in self._index.values():
            if agent_name and not meta.matches_worker(agent_name):
                continue
            if q:
                haystack = f"{meta.name} {meta.description} {' '.join(meta.tags)}".lower()
                if q not in haystack:
                    continue
            results.append(meta)
        return sorted(results, key=lambda m: m.name)

    def get_metadata(self, name: str) -> Optional[SkillMetadata]:
        return self._index.get(name.strip().lower())

    def load_skill(self, name: str) -> Optional[SkillDocument]:
        """Lazy-loads full SKILL.md instructions and enumerates supporting files."""
        meta = self.get_metadata(name)
        if not meta or not meta.skill_file.is_file():
            return None
        try:
            raw = meta.skill_file.read_text(encoding="utf-8", errors="ignore")
        except OSError:
            return None
        _, body = _parse_frontmatter(raw)
        return SkillDocument(
            metadata=meta,
            instructions=body,
            scripts=_list_subfiles(meta.base_dir, "scripts"),
            references=_list_subfiles(meta.base_dir, "references"),
            assets=_list_subfiles(meta.base_dir, "assets"),
        )

    def format_skill_for_prompt(self, name: str) -> str:
        """Formats a loaded skill into an actionable prompt block with tool-mapping shim."""
        doc = self.load_skill(name)
        if not doc:
            return f"Skill '{name}' not found."

        meta = doc.metadata
        portable_dir = _format_portable_dir(meta.base_dir, self.workspace_dir)
        lines = [
            f"### Skill: `{meta.name}`",
            f"- **Description**: {meta.description}",
            f"- **Skill Directory**: `{portable_dir}`",
        ]
        if meta.allowed_tools:
            lines.append(f"- **Declared Allowed Tools**: {', '.join(meta.allowed_tools)}")
        if doc.scripts:
            lines.append(f"- **Scripts**: {', '.join(doc.scripts)}")
        if doc.references:
            lines.append(f"- **References**: {', '.join(doc.references)}")
        if doc.assets:
            lines.append(f"- **Assets**: {', '.join(doc.assets)}")

        lines.append("")
        lines.append(CLAUDE_TOOL_SHIM)
        lines.append("")
        lines.append(doc.instructions)
        return "\n".join(lines).strip()


_default_loader: Optional[SkillLoader] = None


def get_skill_loader(refresh: bool = False) -> SkillLoader:
    """Returns a cached SkillLoader singleton."""
    global _default_loader
    if _default_loader is None:
        _default_loader = SkillLoader()
    elif refresh:
        _default_loader.refresh()
    return _default_loader


def build_skill_index_prompt(
    agent_name: Optional[str] = None,
    max_skills: Optional[int] = None,
) -> str:
    """Builds a compact progressive-disclosure skill index for system prompts."""
    loader = get_skill_loader()
    skills = loader.list_skills(agent_name=agent_name)
    if not skills:
        return ""

    limit = max_skills or int(loader.config.get("max_index_skills", 40))
    shown = skills[:limit]
    lines = [
        "### Available Skills (Progressive Disclosure):",
        "Use `skill_load(name)` to load full instructions, scripts, and references for any relevant skill before executing.",
    ]
    for meta in shown:
        desc = meta.description.replace("\n", " ").strip()
        if len(desc) > 140:
            desc = desc[:137] + "..."
        lines.append(f"- `{meta.name}`: {desc}")
    if len(skills) > limit:
        lines.append(f"- ... ({len(skills) - limit} more; use `skill_list(query)` to search)")
    return "\n".join(lines)


def build_preloaded_skills_prompt(skill_names: Sequence[str]) -> str:
    """Formats explicitly requested skills (e.g. from /skill or Manager plan) for injection."""
    loader = get_skill_loader()
    blocks: List[str] = []
    for raw_name in skill_names:
        name = str(raw_name).strip().lower()
        if not name:
            continue
        if loader.get_metadata(name):
            blocks.append(loader.format_skill_for_prompt(name))
    return "\n\n---\n\n".join(blocks)
