"""Hierarchical Markdown Knowledge Vault Manager Facade.

Coordinates path validation, atomic file persistence, section edits,
and master indexing.
"""

from __future__ import annotations

from pathlib import Path
from typing import Optional

from src.memory.profiles.atomic_file import atomic_write_text
from src.memory.vault.indexer import VaultIndexer
from src.memory.vault.paths import resolve_vault_dir, safe_vault_path
from src.memory.vault.section_editor import (
    delete_section_entry,
    extract_section,
    filter_lines_by_query,
    upsert_section_entry,
)
from src.memory.vault.templates import (
    DEFAULT_DEVICES_MD,
    DEFAULT_PROFILE_MD,
    DEFAULT_RULES_MD,
    DEFAULT_SYSTEM_INFO_MD,
    DEFAULT_TECH_PREFERENCES_MD,
    DEFAULT_WORKFLOWS_MD,
)


class VaultManager:
    """Manages reading, writing, section-grouping, and indexing for the markdown vault."""

    def __init__(self, vault_dir: Optional[str] = None) -> None:
        self.root_dir = resolve_vault_dir(vault_dir)
        self.root_dir.mkdir(parents=True, exist_ok=True)
        self.indexer = VaultIndexer(self.root_dir)
        self._ensure_baseline_files()

    def _ensure_baseline_files(self) -> None:
        """Initializes standard vault files, migrating legacy files if present."""
        self._init_profile()
        self._init_file("rules.md", DEFAULT_RULES_MD)
        self._init_file("system_info.md", DEFAULT_SYSTEM_INFO_MD)
        self._init_file("devices.md", DEFAULT_DEVICES_MD)
        self._init_file("tech_preferences.md", DEFAULT_TECH_PREFERENCES_MD)
        self._init_file("workflows.md", DEFAULT_WORKFLOWS_MD)

    def _init_file(self, filename: str, default_content: str) -> Path:
        target = self.root_dir / filename
        if not target.is_file():
            atomic_write_text(str(target), default_content.strip() + "\n")
        return target

    def _init_profile(self) -> None:
        """Initializes profile.md, migrating legacy core_profile.md and accounts.md if found."""
        profile_path = self.root_dir / "profile.md"
        if profile_path.is_file():
            return

        core_profile = self.root_dir / "core_profile.md"
        accounts = self.root_dir / "accounts.md"

        if core_profile.is_file():
            content = core_profile.read_text(encoding="utf-8").strip()
            if accounts.is_file():
                content += "\n\n" + accounts.read_text(encoding="utf-8").strip()
            atomic_write_text(str(profile_path), content + "\n")
            return

        atomic_write_text(str(profile_path), DEFAULT_PROFILE_MD.strip() + "\n")

    def read(
        self,
        file_path: Optional[str] = None,
        query: Optional[str] = None,
        section: Optional[str] = None,
    ) -> str:
        """Reads or searches content in the vault."""
        if not file_path:
            return self.indexer.search_all(query or "")

        target = safe_vault_path(self.root_dir, file_path)
        if not target.is_file():
            return f"Error: File '{file_path}' not found in memory vault."

        content = target.read_text(encoding="utf-8")
        if section:
            return extract_section(content, section)
        if query:
            return filter_lines_by_query(content, query, file_path)
        return content.strip()

    def add(
        self,
        file_path: str,
        section: str,
        content: str,
        key: Optional[str] = None,
    ) -> str:
        """Adds or updates an entry within a specified section of a markdown file."""
        target = safe_vault_path(self.root_dir, file_path)
        target.parent.mkdir(parents=True, exist_ok=True)

        existing_text = target.read_text(encoding="utf-8") if target.is_file() else ""
        updated_text, status = upsert_section_entry(existing_text, section, content, key)

        atomic_write_text(str(target), updated_text)
        self.indexer.ensure_indexed(file_path)
        return f"Successfully {status} in '{file_path}' under section '## {section}'."

    def remove(self, file_path: str, section: str, key: str) -> str:
        """Removes an entry from a section in a markdown file."""
        target = safe_vault_path(self.root_dir, file_path)
        if not target.is_file():
            return f"Error: File '{file_path}' not found."

        existing_text = target.read_text(encoding="utf-8")
        updated_text, removed = delete_section_entry(existing_text, section, key)

        if not removed:
            return f"Key or pattern '{key}' was not found in '{file_path}' section '## {section}'."

        atomic_write_text(str(target), updated_text)
        return f"Successfully removed '{key}' from '{file_path}' section '## {section}'."

    def create(self, file_path: str, description: str, initial_content: str = "") -> str:
        """Creates a new topic markdown file or subdirectory and updates index.md."""
        target = safe_vault_path(self.root_dir, file_path)
        target.parent.mkdir(parents=True, exist_ok=True)

        if not initial_content.strip():
            title = target.stem.replace("_", " ").title()
            initial_content = f"# {title}\n\n## Overview\n"

        atomic_write_text(str(target), initial_content.strip() + "\n")
        self.indexer.register_entry(file_path, description)
        return f"Created file '{file_path}' and registered in index.md."

    def get_profile_markdown(self) -> str:
        """Returns the current profile.md contents for startup grounding."""
        return self.read("profile.md")

    def get_rules_markdown(self) -> str:
        """Returns the current rules.md contents for startup grounding."""
        return self.read("rules.md")

    def get_system_info_markdown(self) -> str:
        """Returns the current system_info.md contents if present."""
        return self.read("system_info.md")

    def get_optional_markdown(self, filename: str) -> str:
        """Reads a vault markdown file if it exists, returning empty string otherwise."""
        try:
            target = safe_vault_path(self.root_dir, filename)
            if target.is_file():
                return target.read_text(encoding="utf-8").strip()
        except Exception:
            pass
        return ""

    @staticmethod
    def _truncate_block(text: str, max_chars: int, file_hint: str) -> str:
        cleaned = text.strip()
        if not cleaned or len(cleaned) <= max_chars:
            return cleaned
        cutoff = cleaned.rfind("\n", 0, max_chars)
        if cutoff < max_chars // 2:
            cutoff = max_chars
        return (
            cleaned[:cutoff].rstrip()
            + f"\n... [truncated; call memory_read(file=\"{file_hint}\") for full details]"
        )

    def record_dynamic_fact(
        self,
        category: str,
        section: str,
        content: str,
        key: Optional[str] = None,
    ) -> str:
        """Dynamically creates or updates an entry under any category file (e.g. 'devices', 'tech_preferences', 'homelab')."""
        raw_name = category.strip().lower().replace(" ", "_")
        if not raw_name.endswith(".md"):
            raw_name += ".md"

        target = safe_vault_path(self.root_dir, raw_name)
        if not target.is_file():
            title = target.stem.replace("_", " ").title()
            initial_content = f"# {title}\n\n## {section}\n"
            self.create(raw_name, f"User knowledge category for {title}", initial_content)

        return self.add(raw_name, section, content, key=key)

    def get_compact_grounding_digest(
        self,
        include_system: bool = True,
        max_profile_chars: int = 4500,
        max_rules_chars: int = 2500,
        max_devices_chars: int = 2000,
        max_tech_pref_chars: int = 2000,
        max_system_chars: int = 3500,
        max_dirs_chars: int = 3000,
        max_bindings_chars: int = 2000,
    ) -> str:
        """Assembles a token-bounded grounding digest from profile, rules, and system audit files."""
        sections = []

        profile_md = self.get_optional_markdown("profile.md")
        if profile_md:
            sections.append(self._truncate_block(profile_md, max_profile_chars, "profile.md"))

        rules_md = self.get_optional_markdown("rules.md")
        if rules_md:
            sections.append(self._truncate_block(rules_md, max_rules_chars, "rules.md"))

        devices_md = self.get_optional_markdown("devices.md")
        if devices_md:
            sections.append(self._truncate_block(devices_md, max_devices_chars, "devices.md"))

        tech_pref_md = self.get_optional_markdown("tech_preferences.md")
        if tech_pref_md:
            sections.append(self._truncate_block(tech_pref_md, max_tech_pref_chars, "tech_preferences.md"))

        if include_system:
            for fname, limit in (
                ("system_info.md", max_system_chars),
                ("directories.md", max_dirs_chars),
                ("bindings.md", max_bindings_chars),
            ):
                content = self.get_optional_markdown(fname)
                if content:
                    sections.append(self._truncate_block(content, limit, fname))

        return "\n\n".join(s for s in sections if s).strip()
