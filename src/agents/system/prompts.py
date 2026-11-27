"""Prompts and cognitive instructions for SystemAgent."""

from pathlib import Path


def _load_prompt(filename: str, fallback: str) -> str:
    """Loads markdown prompt from agent directory with fallback."""
    candidates = [
        Path(__file__).resolve().parent / "prompt.md",
        Path(__file__).resolve().parent / filename,
        Path("config/prompts") / filename,
        Path(__file__).resolve().parent.parent.parent.parent / "config" / "prompts" / filename,
    ]
    for p in candidates:
        if p.is_file():
            try:
                content = p.read_text(encoding="utf-8").strip()
                if content:
                    return content
            except Exception:
                pass
    return fallback


_SYSTEM_AGENT_DEFAULT_PROMPT = (
    "You are SystemAgent, the native Linux OS, filesystem, Git, and Hyprland execution engine.\n"
    "Configured Workspace Directory: {{WORKSPACE_DIR}}"
)

SYSTEM_AGENT_PROMPT = _load_prompt("system_prompt.md", _SYSTEM_AGENT_DEFAULT_PROMPT)


def get_system_prompt() -> str:
    """Returns the current SystemAgent prompt from disk or default, injecting workspace path."""
    raw = _load_prompt("system_prompt.md", _SYSTEM_AGENT_DEFAULT_PROMPT)
    try:
        from src.agents.factory import load_system_config
        cfg = load_system_config()
        ws = cfg.get("workspace_dir", "workspace")
    except Exception:
        ws = "workspace"

    if "{{WORKSPACE_DIR}}" in raw:
        return raw.replace("{{WORKSPACE_DIR}}", ws)
    return raw + f"\n\nConfigured Workspace Directory: {ws}\n"
