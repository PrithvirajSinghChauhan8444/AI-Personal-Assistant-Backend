"""Cross-platform SKILL.md skill discovery, loading, and worker integration."""

from src.skills.skill_loader import (
    CLAUDE_TOOL_SHIM,
    SkillLoader,
    build_preloaded_skills_prompt,
    build_skill_index_prompt,
    get_skill_loader,
    load_skills_config,
)
from src.skills.skill_models import SkillDocument, SkillMetadata
from src.skills.skill_tools import (
    SKILL_LOCAL_HANDLERS,
    SKILL_TOOLS,
    handle_skill_list,
    handle_skill_load,
)

__all__ = [
    "CLAUDE_TOOL_SHIM",
    "SKILL_LOCAL_HANDLERS",
    "SKILL_TOOLS",
    "SkillDocument",
    "SkillLoader",
    "SkillMetadata",
    "build_preloaded_skills_prompt",
    "build_skill_index_prompt",
    "get_skill_loader",
    "handle_skill_list",
    "handle_skill_load",
    "load_skills_config",
]
