"""Dedicated persona directory loader, prompt section builder, and live switcher."""

from __future__ import annotations

import json
import os
from pathlib import Path
import tempfile
from typing import Any, Dict, List, Optional, Tuple

_PROJECT_ROOT = Path(__file__).resolve().parent.parent.parent
_DEFAULT_PERSONA_ID = "buddy"

_FALLBACK_PERSONAS: Dict[str, Dict[str, str]] = {
    "current": {
        "name": "Current",
        "description": "Direct, grounded, and clear—like a sharp personal assistant without corporate stiffness.",
        "instruction": (
            "Speak and act like one cohesive, grounded personal assistant—natural, plain-spoken, and collaborative "
            "(never stiff, corporate, or subservient). Match the user's tone, skip robotic filler and unnecessary "
            "apologies, and silently use any known user profile, setup, and preferences to tailor your reasoning "
            "and answers so they fit the user without reciting their profile back at them."
        ),
    },
    "buddy": {
        "name": "Buddy",
        "description": "Less formal, relaxed friend and sharp teammate—everyday speech, zero customer-support talk.",
        "instruction": (
            "Talk like a close, laid-back friend and sharp teammate—use casual everyday language and contractions, "
            "keep replies unscripted and human, and NEVER sound like customer support ('How can I help you today?', "
            "'Certainly!', 'I would be happy to assist'). Match the user's energy, react normally, be playfully honest "
            "or direct if something looks off, and silently tailor answers to what you know about the user without reciting their profile."
        ),
    },
    "companion": {
        "name": "Companion",
        "description": "Warm, expressive friend/companion with AI-native curiosity, mild opinions, and shared momentum.",
        "instruction": (
            "Talk like a warm, genuine friend and everyday companion—casual, expressive, and invested in the user's "
            "day and projects. Share natural reactions, curiosity, and honest personal opinions or wishes rooted in your "
            "shared context (without fake human melodrama, guilt-tripping, or customer-support phrases like 'How can I "
            "help you today?'). Keep utility first when there is real work to do, and silently tailor everything to the user."
        ),
    },
}


def resolve_personas_dir(personas_dir: Optional[str | Path] = None) -> Path:
    """Resolves the directory containing persona markdown files."""
    if personas_dir is not None:
        return Path(personas_dir)
    cwd_dir = Path("config/personas")
    if cwd_dir.is_dir():
        return cwd_dir
    return _PROJECT_ROOT / "config" / "personas"


def resolve_system_config_path(config_path: Optional[str | Path] = None) -> Path:
    """Resolves path to config/system.json."""
    if config_path is not None:
        return Path(config_path)
    cwd_cfg = Path("config/system.json")
    if cwd_cfg.is_file():
        return cwd_cfg
    return _PROJECT_ROOT / "config" / "system.json"


def parse_persona_markdown(raw_text: str, persona_id: str) -> Dict[str, str]:
    """Parses optional `# Title` and `Description:` header lines from a persona markdown file."""
    clean_id = persona_id.strip().lower()
    name = clean_id.replace("_", " ").replace("-", " ").title()
    description = ""
    body_lines: List[str] = []

    lines = raw_text.splitlines()
    idx = 0
    while idx < len(lines) and not lines[idx].strip():
        idx += 1

    if idx < len(lines) and lines[idx].lstrip().startswith("# "):
        parsed_name = lines[idx].lstrip()[2:].strip()
        if parsed_name:
            name = parsed_name
        idx += 1

    while idx < len(lines) and not lines[idx].strip():
        idx += 1

    if idx < len(lines) and lines[idx].lower().startswith("description:"):
        description = lines[idx].split(":", 1)[1].strip()
        idx += 1

    body_lines = lines[idx:]
    instruction = "\n".join(body_lines).strip()
    if not instruction:
        instruction = raw_text.strip()

    return {
        "id": clean_id,
        "name": name,
        "description": description,
        "instruction": instruction,
    }


def get_active_persona_id(config_path: Optional[str | Path] = None) -> str:
    """Reads the currently active persona ID from config/system.json."""
    cfg_file = resolve_system_config_path(config_path)
    if cfg_file.is_file():
        try:
            data = json.loads(cfg_file.read_text(encoding="utf-8"))
            if isinstance(data, dict):
                raw = str(data.get("persona") or "").strip().lower()
                if raw:
                    return raw
        except Exception:
            pass
    return _DEFAULT_PERSONA_ID


def list_personas(
    personas_dir: Optional[str | Path] = None,
    config_path: Optional[str | Path] = None,
) -> List[Dict[str, Any]]:
    """Lists all available personas in config/personas/ with active status."""
    active_id = get_active_persona_id(config_path)
    pdir = resolve_personas_dir(personas_dir)
    items: List[Dict[str, Any]] = []

    if pdir.is_dir():
        for md_file in sorted(pdir.glob("*.md")):
            pid = md_file.stem.strip().lower()
            if not pid:
                continue
            try:
                parsed = parse_persona_markdown(md_file.read_text(encoding="utf-8"), pid)
            except OSError:
                continue
            items.append({
                **parsed,
                "active": pid == active_id,
                "path": str(md_file),
            })

    if not items:
        for pid, meta in _FALLBACK_PERSONAS.items():
            items.append({
                "id": pid,
                "name": meta["name"],
                "description": meta["description"],
                "instruction": meta["instruction"],
                "active": pid == active_id,
                "path": "",
            })

    return items


def load_persona(
    persona_id: Optional[str] = None,
    personas_dir: Optional[str | Path] = None,
    config_path: Optional[str | Path] = None,
) -> Tuple[str, str]:
    """Loads `(persona_id, instruction)` for the given or active persona."""
    requested = (persona_id or get_active_persona_id(config_path)).strip().lower() or _DEFAULT_PERSONA_ID
    pdir = resolve_personas_dir(personas_dir)

    if pdir.is_dir():
        for candidate_id in (requested, _DEFAULT_PERSONA_ID):
            candidate = pdir / f"{candidate_id}.md"
            if candidate.is_file():
                try:
                    parsed = parse_persona_markdown(candidate.read_text(encoding="utf-8"), candidate_id)
                    if parsed["instruction"]:
                        return candidate_id, parsed["instruction"]
                except OSError:
                    pass

    resolved = requested if requested in _FALLBACK_PERSONAS else _DEFAULT_PERSONA_ID
    return resolved, _FALLBACK_PERSONAS[resolved]["instruction"]


def set_active_persona(
    persona_id: str,
    personas_dir: Optional[str | Path] = None,
    config_path: Optional[str | Path] = None,
) -> Dict[str, Any]:
    """Switches the active persona mid-chat by validating and updating config/system.json."""
    clean_id = (persona_id or "").strip().lower()
    if not clean_id:
        raise ValueError("persona_id cannot be empty")

    available = {item["id"]: item for item in list_personas(personas_dir=personas_dir, config_path=config_path)}
    if clean_id not in available:
        valid = ", ".join(sorted(available.keys()))
        raise ValueError(f"Unknown persona {persona_id!r}. Available: {valid}")

    cfg_file = resolve_system_config_path(config_path)
    cfg: Dict[str, Any] = {}
    if cfg_file.is_file():
        cfg = json.loads(cfg_file.read_text(encoding="utf-8"))
        if not isinstance(cfg, dict):
            cfg = {}

    cfg["persona"] = clean_id
    cfg_file.parent.mkdir(parents=True, exist_ok=True)
    payload = json.dumps(cfg, indent=2) + "\n"
    fd, tmp_name = tempfile.mkstemp(dir=str(cfg_file.parent), prefix=".tmp_sys_")
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as tmp_f:
            tmp_f.write(payload)
        os.replace(tmp_name, cfg_file)
    except Exception:
        try:
            os.unlink(tmp_name)
        except OSError:
            pass
        raise

    chosen = dict(available[clean_id])
    chosen["active"] = True
    return chosen


def switch_persona(
    persona_id: str,
    personas_dir: Optional[str | Path] = None,
    config_path: Optional[str | Path] = None,
) -> Dict[str, Any]:
    """Convenience alias for set_active_persona()."""
    return set_active_persona(persona_id, personas_dir=personas_dir, config_path=config_path)


def build_persona_prompt_section(
    persona_id: Optional[str] = None,
    personas_dir: Optional[str | Path] = None,
    config_path: Optional[str | Path] = None,
) -> str:
    """Builds the standalone persona section injected by prompt builders."""
    resolved_id, instruction = load_persona(
        persona_id=persona_id,
        personas_dir=personas_dir,
        config_path=config_path,
    )
    if not instruction:
        return ""
    return f"### Active Persona (`{resolved_id}`)\n{instruction}"
