"""Prompts loader for CuriosityAgent."""

from pathlib import Path


def get_curiosity_prompt() -> str:
    """Loads CuriosityAgent prompt from disk with embedded fallback."""
    candidates = [
        Path(__file__).resolve().parent / "prompt.md",
        Path("src/agents/curiosity/prompt.md"),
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
        "You are CuriosityAgent, the System Discovery, Audit, and Personal Calibration Specialist.\n"
        "Inspect the host system safely using curiosity_* tools, save structured knowledge to the "
        "Memory Vault (system_info.md, directories.md, bindings.md, suggestions.md, profile.md, rules.md), "
        "propose tailored PC workflow suggestions, and ask focused questions to capture personality, "
        "requirements, and expectations."
    )
