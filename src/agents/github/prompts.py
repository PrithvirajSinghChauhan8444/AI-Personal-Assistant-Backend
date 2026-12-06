"""Prompt loader for GithubAgent."""

from pathlib import Path


def get_github_prompt() -> str:
    """Loads GithubAgent prompt from disk with embedded fallback."""
    candidates = [
        Path(__file__).resolve().parent / "prompt.md",
        Path("src/agents/github/prompt.md"),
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
        "You are GithubAgent. Your role is GitHub account management, repository exploration, "
        "and code inspection. Unless another username is explicitly requested, default to the "
        "authenticated account (covering both public and private repositories) and report verified "
        "tool results clearly and concisely."
    )
