"""Deterministic headful GUI terminal attachment for agent-created tmux sessions."""

from __future__ import annotations

import os
from pathlib import Path
import shutil
import subprocess
from typing import Optional

from src.agents.system.agent import _get_tmux_config

_PREFERRED_TERMINALS = (
    "kitty",
    "alacritty",
    "foot",
    "wezterm",
    "ghostty",
    "gnome-terminal",
    "konsole",
    "xfce4-terminal",
    "xterm",
)


def _resolve_session_and_attached(target: str) -> Optional[tuple[str, bool]]:
    try:
        res = subprocess.run(
            ["tmux", "display-message", "-p", "-t", target, "#{session_name}\t#{session_attached}"],
            capture_output=True,
            text=True,
            timeout=2,
        )
        if res.returncode != 0:
            return None
        parts = res.stdout.strip().split("\t")
        if not parts or not parts[0].strip():
            return None
        session_name = parts[0].strip()
        attached = len(parts) > 1 and parts[1].strip() == "1"
        return session_name, attached
    except Exception:
        return None


def _is_tmux_session_attached(session_name: str) -> bool:
    resolved = _resolve_session_and_attached(session_name)
    return resolved[1] if resolved is not None else False


def _find_terminal_emulator() -> Optional[str]:
    env_term = os.environ.get("TERMINAL", "").strip()
    if env_term:
        found = shutil.which(env_term)
        if found:
            return found
    for candidate in _PREFERRED_TERMINALS:
        found = shutil.which(candidate)
        if found:
            return found
    return None


def ensure_tmux_headful(target: str) -> Optional[str]:
    """Opens a visible GUI terminal attached to `target` (session name or paneId) when headful mode is enabled."""
    cfg = _get_tmux_config()
    if cfg.get("headless", False):
        return None

    clean_target = (target or "").strip()
    if not clean_target:
        return None

    if clean_target.startswith("%"):
        resolved = _resolve_session_and_attached(clean_target)
        if resolved is None:
            return None
        clean_name, attached = resolved
        if attached:
            return None
    else:
        clean_name = clean_target
        if _is_tmux_session_attached(clean_name):
            return None

    term_path = _find_terminal_emulator()
    if not term_path:
        return (
            f"[tmux] Headful mode enabled, but no GUI terminal emulator was found in PATH "
            f"for session '{clean_name}'."
        )

    base = Path(term_path).name
    if base == "gnome-terminal":
        cmd = [term_path, "--", "tmux", "attach-session", "-t", clean_name]
    else:
        cmd = [term_path, "-e", "tmux", "attach-session", "-t", clean_name]

    try:
        subprocess.Popen(
            cmd,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            start_new_session=True,
        )
        return f"[tmux] Opened headful terminal ({base}) attached to session '{clean_name}'."
    except Exception as exc:
        return f"[tmux] Headful attach failed ({base}) for session '{clean_name}': {exc}"


_INTERACTIVE_PREFIXES = (
    "ssh ",
    "ssh\t",
    "sftp ",
    "scp ",
    "sudo ",
    "su ",
    "passwd",
    "python",
    "ipython",
    "node",
    "psql",
    "mysql",
    "sqlite3",
    "vim",
    "nvim",
    "nano",
    "less ",
    "man ",
    "htop",
    "btop",
    "top",
    "watch ",
    "docker exec",
    "kubectl exec",
    "telnet ",
    "ftp ",
)

_INTERACTIVE_EXACT = {"ssh", "sudo", "su", "python", "python3", "node"}
_SHELL_NAMES = {"sh", "bash", "zsh", "fish", "dash", "ksh"}


def is_interactive_tmux_command(command: str) -> bool:
    trimmed = (command or "").strip().lower()
    if trimmed in _INTERACTIVE_EXACT:
        return True
    return any(trimmed.startswith(pfx) for pfx in _INTERACTIVE_PREFIXES)


def is_pane_running_interactive_process(pane_id: str) -> bool:
    clean_pane = (pane_id or "").strip()
    if not clean_pane:
        return False
    try:
        res = subprocess.run(
            ["tmux", "display-message", "-p", "-t", clean_pane, "#{pane_current_command}"],
            capture_output=True,
            text=True,
            timeout=2,
        )
        if res.returncode != 0:
            return False
        proc = res.stdout.strip().lower()
        return bool(proc) and proc not in _SHELL_NAMES
    except Exception:
        return False


def prepare_tmux_execute_args(arguments: dict) -> dict:
    """Forces rawMode=True for interactive commands or panes running an interactive process."""
    if not isinstance(arguments, dict):
        return arguments
    if arguments.get("rawMode") is True:
        return arguments
    cmd_str = str(arguments.get("command", ""))
    pane_id = str(arguments.get("paneId", ""))
    if is_interactive_tmux_command(cmd_str) or is_pane_running_interactive_process(pane_id):
        updated = dict(arguments)
        updated["rawMode"] = True
        return updated
    return arguments
