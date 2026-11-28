"""Prompt loader for ConfigAgent."""

from pathlib import Path


def get_config_prompt() -> str:
    """Loads ConfigAgent prompt from disk with embedded fallback."""
    candidates = [
        Path(__file__).resolve().parent / "prompt.md",
        Path("src/agents/config/prompt.md"),
    ]
    for p in candidates:
        if p.is_file():
            try:
                content = p.read_text(encoding="utf-8").strip()
                if content:
                    return content
            except Exception:
                pass
    return (
        "You are ConfigAgent, the assistant's self-configuration specialist. "
        "Inspect current configuration with config_list_* / config_get_system before mutating, "
        "apply changes strictly through config_set_* tools, and report verified outcomes concisely."
    )
