"""Prompts and cognitive instructions for MemoryAgent."""

from pathlib import Path


def _load_prompt(filename: str, fallback: str) -> str:
    """Loads markdown prompt from agent directory with fallback."""
    candidates = [
        Path(__file__).resolve().parent / filename,
        Path(__file__).resolve().parent / "prompt.md",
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


_MEMORY_AGENT_DEFAULT_PROMPT = (
    "You are MemoryAgent, the personal knowledge curator. "
    "Search/read memory before answering recall questions, persist durable facts before confirming, "
    "and resolve contradictions using memory_remove or memory_delete."
)

MEMORY_AGENT_PROMPT = _load_prompt("memory_prompt.md", _MEMORY_AGENT_DEFAULT_PROMPT)


def get_memory_prompt() -> str:
    """Returns the current MemoryAgent prompt from disk or default."""
    return _load_prompt("memory_prompt.md", _MEMORY_AGENT_DEFAULT_PROMPT)


def get_memory_worker_prompt() -> str:
    """Alias for get_memory_prompt to maintain backward compatibility."""
    return get_memory_prompt()
