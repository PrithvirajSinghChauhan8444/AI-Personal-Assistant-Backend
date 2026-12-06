"""Runtime self-identity and host environment context builder for agents."""

from __future__ import annotations

from contextlib import contextmanager
import contextvars
from datetime import datetime
import getpass
import os
from pathlib import Path
import platform
import socket
import sys
from typing import Any, Dict, Iterator, Optional


_current_turn_channel: contextvars.ContextVar[Optional[str]] = contextvars.ContextVar(
    "current_turn_channel",
    default=None,
)


def get_current_turn_channel() -> Optional[str]:
    """Returns the client adapter/channel for the active async turn context, if set."""
    return _current_turn_channel.get()


@contextmanager
def turn_channel_scope(channel: Optional[str]) -> Iterator[None]:
    """Binds the active client adapter/channel to the current async execution context."""
    normalized = str(channel).strip() if channel else None
    token = _current_turn_channel.set(normalized or None)
    try:
        yield
    finally:
        _current_turn_channel.reset(token)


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
    minimal: bool = False,
    channel: Optional[str] = None,
) -> str:
    """Builds a concise, authoritative self-identity and host environment block.

    When minimal=True, emits only identity, local time, and artifacts dir for non-OS agents.
    """
    cfg = _load_runtime_paths()
    local_now = datetime.now().astimezone().isoformat(timespec="seconds")
    tz_cfg = cfg.get("timezone", "local")
    effective_channel = (channel or get_current_turn_channel() or "").strip()

    lines = [
        "### Agent Self-Identity & Host Environment (Live Runtime):",
        f"- **Agent**: `{agent_name}`",
    ]
    if model_name:
        lines.append(f"- **Model**: `{model_name}`")
    if session_id:
        lines.append(f"- **Session ID**: `{session_id}`")
    if effective_channel:
        lines.append(f"- **Client Adapter / Channel**: `{effective_channel}`")

    if minimal:
        lines.append(f"- **Local Time**: `{local_now}` (configured timezone: `{tz_cfg}`)")
        artifacts_dir = cfg.get("artifacts_dir")
        if artifacts_dir:
            lines.append(f"- **Artifacts Dir**: `{artifacts_dir}`")
        if extra_details:
            for key, value in extra_details.items():
                lines.append(f"- **{key}**: {value}")
        return "\n".join(lines)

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


def compose_agent_system_prompt(
    base_prompt: str,
    agent_name: str,
    model_client: Any = None,
    session_id: Optional[str] = None,
    memory_engine: Any = None,
    minimal_env: bool = False,
    include_grounding: bool = True,
    include_system_grounding: bool = True,
    include_persona: bool = True,
    channel: Optional[str] = None,
) -> str:
    """Assembles base prompt with a separate persona section, runtime environment context, and memory grounding."""
    sections = [base_prompt.strip()] if base_prompt and base_prompt.strip() else []

    if include_persona:
        try:
            from src.agents.personas import build_persona_prompt_section
            persona_section = build_persona_prompt_section()
            if persona_section:
                sections.append(persona_section)
        except Exception:
            pass

    try:
        model_name = (
            getattr(model_client, "model_name", None)
            or getattr(model_client, "model_id", None)
        )
        env_ctx = build_runtime_environment_context(
            agent_name=agent_name,
            model_name=model_name,
            session_id=session_id,
            minimal=minimal_env,
            channel=channel,
        )
        if env_ctx:
            sections.append(env_ctx)
    except Exception:
        pass

    effective_prompt = "\n\n".join(sections)
    if include_grounding and memory_engine is not None and hasattr(memory_engine, "build_grounding_prompt"):
        try:
            try:
                grounding = memory_engine.build_grounding_prompt(include_system=include_system_grounding)
            except TypeError:
                grounding = memory_engine.build_grounding_prompt()
            if grounding and "=== User Context and Memory Grounding ===" not in effective_prompt:
                effective_prompt = f"{effective_prompt}\n\n{grounding}".strip()
        except Exception:
            pass

    return effective_prompt
