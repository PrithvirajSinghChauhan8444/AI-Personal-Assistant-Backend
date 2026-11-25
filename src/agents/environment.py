"""Runtime self-identity and host environment context builder for agents."""

from __future__ import annotations

from datetime import datetime
import getpass
import os
from pathlib import Path
import platform
import socket
import sys
from typing import Any, Dict, Optional


def _read_os_pretty_name() -> str:
    """Reads PRETTY_NAME from /etc/os-release when available."""
    os_release = Path("/etc/os-release")
    if not os_release.is_file():
        return ""
    try:
        for line in os_release.read_text(encoding="utf-8", errors="ignore").splitlines():
            if line.startswith("PRETTY_NAME="):
                return line.split("=", 1)[1].strip().strip('"').strip("'")
    except Exception:
        pass
    return ""


def _load_runtime_paths() -> Dict[str, Any]:
    """Loads configured workspace, artifacts, memory, and timezone settings."""
    try:
        from src.agents.factory import load_system_config
        cfg = load_system_config()
        if isinstance(cfg, dict):
            return cfg
    except Exception:
        pass
    return {}


def build_runtime_environment_context(
    agent_name: str,
    model_name: Optional[str] = None,
    session_id: Optional[str] = None,
    extra_details: Optional[Dict[str, str]] = None,
) -> str:
    """Builds a concise, authoritative self-identity and host environment block."""
    cfg = _load_runtime_paths()

    try:
        user = getpass.getuser()
    except Exception:
        user = os.environ.get("USER") or os.environ.get("LOGNAME") or "unknown"

    try:
        hostname = socket.gethostname()
    except Exception:
        hostname = "unknown"

    os_pretty = _read_os_pretty_name()
    kernel = f"{platform.system()} {platform.release()} ({platform.machine()})"
    os_desc = f"{os_pretty} — {kernel}" if os_pretty else kernel

    shell = os.environ.get("SHELL", "unknown")
    desktop = os.environ.get("XDG_CURRENT_DESKTOP") or "headless"
    wayland = os.environ.get("WAYLAND_DISPLAY") or "none"
    x11 = os.environ.get("DISPLAY") or "none"
    hyprland = "active" if os.environ.get("HYPRLAND_INSTANCE_SIGNATURE") else "inactive"

    local_now = datetime.now().astimezone().isoformat(timespec="seconds")
    tz_cfg = cfg.get("timezone", "local")

    lines = [
        "### Agent Self-Identity & Host Environment (Live Runtime):",
        f"- **Role & Mindset**: You are `{agent_name}`, a helpful, autonomous assistant. Focus on achieving the user's true desired outcome using context and your live environment—not just executing literal surface wording.",
        f"- **Agent**: `{agent_name}`",
    ]
    if model_name:
        lines.append(f"- **Model**: `{model_name}`")
    if session_id:
        lines.append(f"- **Session ID**: `{session_id}`")

    lines.extend([
        f"- **OS / Kernel**: {os_desc}",
        f"- **User @ Host**: `{user}@{hostname}` (Home: `{Path.home()}`)",
        f"- **Shell**: `{shell}`",
        f"- **Desktop / Display**: desktop=`{desktop}`, wayland=`{wayland}`, x11=`{x11}`, hyprland=`{hyprland}`",
        f"- **Backend CWD**: `{os.getcwd()}`",
        f"- **Python Runtime**: `{sys.executable}`",
        f"- **Local Time**: `{local_now}` (configured timezone: `{tz_cfg}`)",
    ])

    workspace_dir = cfg.get("workspace_dir")
    artifacts_dir = cfg.get("artifacts_dir")
    memory_dir = cfg.get("memory_dir")
    allowed_roots = cfg.get("allowed_access_roots")

    if workspace_dir:
        lines.append(f"- **Workspace Dir**: `{workspace_dir}`")
    if artifacts_dir:
        lines.append(f"- **Artifacts Dir**: `{artifacts_dir}`")
    if memory_dir:
        lines.append(f"- **Memory Dir**: `{memory_dir}`")
    if isinstance(allowed_roots, list) and allowed_roots:
        roots_str = ", ".join(f"`{r}`" for r in allowed_roots)
        lines.append(f"- **Allowed Access Roots**: {roots_str}")

    if extra_details:
        for key, value in extra_details.items():
            lines.append(f"- **{key}**: {value}")

    return "\n".join(lines)
