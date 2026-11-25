"""Read-only System Curiosity & Audit Scanner and Vault Persistence Engine.

Safely discovers host hardware, OS/distro, desktop compositor/shell stack
(Hyprland, DMS, Zsh, Kitty, tmux), keybindings, directory purposes, installed/used
applications, and personal profile gaps, then persists structured markdown into the
Layer 5 Memory Vault.
"""

from __future__ import annotations

from collections import Counter
from datetime import datetime
import json
import os
from pathlib import Path
import platform
import re
import shutil
import socket
import subprocess
from typing import Any, Dict, Iterable, List, Optional, Sequence, Set, Tuple

from src.memory.profiles.atomic_file import atomic_write_text
from src.memory.vault.vault_manager import VaultManager

_SECRET_FILENAME_TOKENS = (
    ".env",
    "secret",
    "token",
    "credential",
    "password",
    "passwd",
    "id_rsa",
    "id_ed25519",
    "id_ecdsa",
    "netrc",
    "pgpass",
)

_SENSITIVE_LINE_RE = re.compile(
    r"(?:api[_-]?key|secret|token|password|passwd|private[_-]?key|bearer|client_secret|auth_header)\s*[:=]",
    re.IGNORECASE,
)

_SKIP_DIR_NAMES: Set[str] = {
    ".git",
    "node_modules",
    ".venv",
    "venv",
    "__pycache__",
    ".cache",
    ".ssh",
    ".gnupg",
    ".pki",
    ".mozilla",
    ".thunderbird",
    "Trash",
    ".local",
    "Cache",
    "CachedData",
    "GPUCache",
    "Code Cache",
    "target",
    "dist",
    "build",
    ".pytest_cache",
    ".mypy_cache",
}

_DESKTOP_SHELL_CANDIDATES = (
    "dms",
    "DankMaterialShell",
    "quickshell",
    "waybar",
    "ags",
    "eww",
    "swaync",
    "dunst",
    "mako",
    "rofi",
    "wofi",
    "fuzzel",
    "walker",
    "hyprpaper",
    "swww",
    "hypridle",
    "hyprlock",
)

_CLI_POWER_TOOLS = (
    "zsh",
    "bash",
    "fish",
    "kitty",
    "alacritty",
    "foot",
    "wezterm",
    "tmux",
    "zellij",
    "nvim",
    "vim",
    "helix",
    "code",
    "cursor",
    "zed",
    "git",
    "gh",
    "lazygit",
    "rg",
    "ripgrep",
    "fd",
    "fzf",
    "eza",
    "bat",
    "zoxide",
    "btop",
    "htop",
    "fastfetch",
    "yazi",
    "ranger",
    "docker",
    "podman",
    "kubectl",
    "go",
    "python3",
    "uv",
    "node",
    "bun",
    "cargo",
    "rustc",
    "hyprctl",
    "dms",
    "quickshell",
    "wl-copy",
    "grim",
    "slurp",
    "pactl",
    "wpctl",
    "brightnessctl",
    "playerctl",
    "paru",
    "yay",
    "pacman",
)


def _run_cmd(args: Sequence[str], timeout: float = 2.5) -> Tuple[int, str]:
    """Runs a read-only subprocess safely with strict timeout."""
    if not args or not shutil.which(args[0]):
        return 127, ""
    try:
        res = subprocess.run(
            list(args),
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
        return res.returncode, (res.stdout or "").strip()
    except Exception:
        return 1, ""


def _read_text_safe(path: Path, max_bytes: int = 128_000) -> str:
    """Reads UTF-8 text safely up to max_bytes, returning empty string on error."""
    try:
        if not path.is_file():
            return ""
        if any(tok in path.name.lower() for tok in _SECRET_FILENAME_TOKENS):
            return ""
        with path.open("r", encoding="utf-8", errors="ignore") as f:
            return f.read(max_bytes)
    except Exception:
        return ""


def _parse_os_release() -> Dict[str, str]:
    info: Dict[str, str] = {}
    text = _read_text_safe(Path("/etc/os-release"), max_bytes=16_384)
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        info[k.strip()] = v.strip().strip('"').strip("'")
    return info


def _read_meminfo() -> Dict[str, float]:
    mem: Dict[str, float] = {}
    text = _read_text_safe(Path("/proc/meminfo"), max_bytes=16_384)
    for line in text.splitlines():
        if ":" not in line:
            continue
        key, rest = line.split(":", 1)
        parts = rest.strip().split()
        if not parts:
            continue
        try:
            kb = float(parts[0])
            mem[key.strip()] = round(kb / (1024 * 1024), 2)
        except ValueError:
            continue
    return mem


def _read_cpu_info() -> Dict[str, Any]:
    model = ""
    cores = os.cpu_count() or 0
    text = _read_text_safe(Path("/proc/cpuinfo"), max_bytes=65_536)
    for line in text.splitlines():
        if line.lower().startswith("model name") and ":" in line:
            model = line.split(":", 1)[1].strip()
            break
    if not model:
        rc, out = _run_cmd(["lscpu"])
        if rc == 0:
            for line in out.splitlines():
                if "Model name:" in line:
                    model = line.split(":", 1)[1].strip()
                    break
    return {"model": model or platform.processor() or "unknown", "logical_cores": cores}


def _read_gpus() -> List[str]:
    rc, out = _run_cmd(["lspci"])
    gpus: List[str] = []
    if rc == 0:
        for line in out.splitlines():
            lower = line.lower()
            if any(tag in lower for tag in ("vga compatible", "3d controller", "display controller")):
                desc = line.split(": ", 1)[1].strip() if ": " in line else line.strip()
                gpus.append(desc)
    return gpus


def _read_storage() -> List[Dict[str, str]]:
    mounts: List[Dict[str, str]] = []
    rc, out = _run_cmd(["df", "-hP", "--output=source,fstype,size,used,avail,pcent,target"])
    if rc == 0:
        lines = out.splitlines()
        for line in lines[1:]:
            parts = line.split()
            if len(parts) < 7:
                continue
            src, fstype, size, used, avail, pcent, target = parts[:7]
            if fstype in ("tmpfs", "devtmpfs", "efivarfs", "squashfs", "overlay"):
                continue
            if not (target == "/" or target.startswith(("/home", "/mnt", "/run/media", "/boot"))):
                continue
            mounts.append({
                "source": src,
                "fstype": fstype,
                "size": size,
                "used": used,
                "avail": avail,
                "use_pct": pcent,
                "mount": target,
            })
    return mounts


def _read_batteries() -> List[Dict[str, str]]:
    batteries: List[Dict[str, str]] = []
    ps_dir = Path("/sys/class/power_supply")
    if not ps_dir.is_dir():
        return batteries
    for entry in sorted(ps_dir.iterdir()):
        if not entry.name.upper().startswith("BAT"):
            continue
        cap = _read_text_safe(entry / "capacity", max_bytes=64).strip()
        status = _read_text_safe(entry / "status", max_bytes=64).strip()
        if cap or status:
            batteries.append({
                "name": entry.name,
                "capacity": f"{cap}%" if cap else "unknown",
                "status": status or "unknown",
            })
    return batteries


def _read_hypr_monitors() -> List[Dict[str, Any]]:
    rc, out = _run_cmd(["hyprctl", "monitors", "-j"])
    if rc != 0 or not out:
        return []
    try:
        raw = json.loads(out)
        if not isinstance(raw, list):
            return []
        monitors = []
        for m in raw:
            monitors.append({
                "name": m.get("name", ""),
                "description": m.get("description", ""),
                "width": m.get("width"),
                "height": m.get("height"),
                "refreshRate": round(float(m.get("refreshRate", 0)), 1) if m.get("refreshRate") else None,
                "scale": m.get("scale"),
                "focused": bool(m.get("focused", False)),
                "activeWorkspace": (m.get("activeWorkspace") or {}).get("name"),
            })
        return monitors
    except Exception:
        return []


def _detect_running_processes() -> Set[str]:
    rc, out = _run_cmd(["ps", "-eo", "comm"])
    if rc != 0 or not out:
        return set()
    return {line.strip().lower() for line in out.splitlines()[1:] if line.strip()}


def scan_desktop_stack_and_shell(home_dir: Optional[Path] = None) -> Dict[str, Any]:
    """Detects compositor, desktop shell (e.g. DMS), terminal, shell, and config paths."""
    home = home_dir or Path.home()
    config_dir = home / ".config"
    procs = _detect_running_processes()

    shell_path = os.environ.get("SHELL", "")
    shell_name = Path(shell_path).name if shell_path else "unknown"
    term_env = os.environ.get("TERM_PROGRAM") or os.environ.get("TERM") or ""
    editor_env = os.environ.get("EDITOR") or os.environ.get("VISUAL") or ""

    # Detect terminal emulator
    terminal = "unknown"
    for cand in ("kitty", "alacritty", "foot", "wezterm", "ghostty", "konsole", "gnome-terminal"):
        if cand in procs or (config_dir / cand).exists():
            terminal = cand
            break
    if terminal == "unknown" and term_env:
        terminal = term_env

    # Detect compositor / WM
    wm = os.environ.get("XDG_CURRENT_DESKTOP") or "unknown"
    if os.environ.get("HYPRLAND_INSTANCE_SIGNATURE") or "hyprland" in procs or (config_dir / "hypr").is_dir():
        wm = "Hyprland"

    # Detect desktop shell / bar / launcher components
    detected_shells: List[str] = []
    for cand in _DESKTOP_SHELL_CANDIDATES:
        cand_lower = cand.lower()
        has_proc = cand_lower in procs or any(cand_lower in p for p in procs)
        has_cfg = (config_dir / cand).exists() or (config_dir / cand_lower).exists()
        has_bin = shutil.which(cand_lower) is not None
        if has_proc or has_cfg or (cand_lower in ("dms", "quickshell") and has_bin):
            state = "running" if has_proc else ("configured" if has_cfg else "installed")
            detected_shells.append(f"{cand} ({state})")

    # Key config files present
    config_files: Dict[str, str] = {}
    probe_paths = {
        "hyprland": config_dir / "hypr" / "hyprland.conf",
        "dms": config_dir / "dms",
        "dank_material_shell": config_dir / "DankMaterialShell",
        "quickshell": config_dir / "quickshell",
        "kitty": config_dir / "kitty" / "kitty.conf",
        "zshrc": home / ".zshrc",
        "zprofile": home / ".zprofile",
        "bashrc": home / ".bashrc",
        "tmux": home / ".tmux.conf",
        "starship": config_dir / "starship.toml",
        "mimeapps": config_dir / "mimeapps.list",
    }
    for key, p in probe_paths.items():
        if p.exists():
            config_files[key] = str(p)

    # Extract safe zsh/shell plugins & theme hints
    shell_plugins: List[str] = []
    zshrc_text = _read_text_safe(home / ".zshrc", max_bytes=65_536)
    if zshrc_text:
        if "oh-my-zsh" in zshrc_text:
            shell_plugins.append("oh-my-zsh")
        if "starship" in zshrc_text:
            shell_plugins.append("starship")
        if "zinit" in zshrc_text:
            shell_plugins.append("zinit")
        if "powerlevel10k" in zshrc_text or "p10k" in zshrc_text:
            shell_plugins.append("powerlevel10k")
        if "zoxide" in zshrc_text:
            shell_plugins.append("zoxide")
        if "fzf" in zshrc_text:
            shell_plugins.append("fzf")
        if not editor_env:
            m = re.search(r"export\s+(?:EDITOR|VISUAL)=['\"]?([^\s'\"]+)", zshrc_text)
            if m:
                editor_env = m.group(1)

    available_cli = [tool for tool in _CLI_POWER_TOOLS if shutil.which(tool)]

    return {
        "window_manager": wm,
        "display_server": "Wayland" if os.environ.get("WAYLAND_DISPLAY") else ("X11" if os.environ.get("DISPLAY") else "headless"),
        "desktop_shell_components": detected_shells,
        "shell": shell_name,
        "shell_path": shell_path,
        "shell_plugins": shell_plugins,
        "terminal": terminal,
        "editor": editor_env or "unset",
        "config_locations": config_files,
        "available_cli_tools": available_cli,
    }


def scan_hardware_and_os(home_dir: Optional[Path] = None) -> Dict[str, Any]:
    """Scans OS/distro, hardware specs, displays, audio, and desktop stack."""
    os_rel = _parse_os_release()
    mem = _read_meminfo()
    cpu = _read_cpu_info()
    gpus = _read_gpus()
    storage = _read_storage()
    batteries = _read_batteries()
    monitors = _read_hypr_monitors()
    stack = scan_desktop_stack_and_shell(home_dir=home_dir)

    audio_server = "unknown"
    rc, pactl_out = _run_cmd(["pactl", "info"])
    if rc == 0 and pactl_out:
        for line in pactl_out.splitlines():
            if line.lower().startswith("server name:"):
                audio_server = line.split(":", 1)[1].strip()
                break
    elif shutil.which("wpctl"):
        audio_server = "PipeWire / WirePlumber"

    return {
        "hostname": socket.gethostname(),
        "user": os.environ.get("USER") or os.environ.get("LOGNAME") or "unknown",
        "home_dir": str(home_dir or Path.home()),
        "os_name": os_rel.get("PRETTY_NAME") or os_rel.get("NAME") or platform.system(),
        "os_id": os_rel.get("ID", "linux"),
        "kernel": f"{platform.system()} {platform.release()} ({platform.machine()})",
        "cpu": cpu,
        "ram_total_gb": mem.get("MemTotal", 0.0),
        "ram_available_gb": mem.get("MemAvailable", 0.0),
        "swap_total_gb": mem.get("SwapTotal", 0.0),
        "gpus": gpus,
        "storage": storage,
        "batteries": batteries,
        "monitors": monitors,
        "audio_server": audio_server,
        "desktop_stack": stack,
    }


def _resolve_hypr_includes(
    root_conf: Path,
    visited: Optional[Set[Path]] = None,
    max_files: int = 35,
) -> List[Path]:
    """Collects hyprland.conf and sourced config files safely."""
    if visited is None:
        visited = set()
    resolved_root = root_conf.resolve()
    if resolved_root in visited or not resolved_root.is_file() or len(visited) >= max_files:
        return []
    visited.add(resolved_root)
    files = [resolved_root]

    text = _read_text_safe(resolved_root, max_bytes=128_000)
    for line in text.splitlines():
        clean = line.split("#", 1)[0].strip()
        if not clean.lower().startswith("source"):
            continue
        if "=" not in clean:
            continue
        _, raw_target = clean.split("=", 1)
        raw_target = raw_target.strip()
        if not raw_target:
            continue
        expanded = os.path.expanduser(os.path.expandvars(raw_target))
        target_path = Path(expanded)
        if not target_path.is_absolute():
            target_path = resolved_root.parent / target_path
        if "*" in str(target_path):
            for match in sorted(target_path.parent.glob(target_path.name)):
                files.extend(_resolve_hypr_includes(match, visited, max_files=max_files))
        else:
            files.extend(_resolve_hypr_includes(target_path, visited, max_files=max_files))
    return files


def _substitute_hypr_vars(value: str, variables: Dict[str, str]) -> str:
    result = value
    for var_name, var_val in sorted(variables.items(), key=lambda kv: len(kv[0]), reverse=True):
        result = result.replace(f"${var_name}", var_val)
    return result


def scan_bindings(home_dir: Optional[Path] = None) -> Dict[str, Any]:
    """Extracts Hyprland, Kitty, Zsh, DMS, and Tmux keybindings & aliases."""
    home = home_dir or Path.home()
    config_dir = home / ".config"

    hypr_vars: Dict[str, str] = {}
    hypr_binds: List[Dict[str, str]] = []
    seen_binds: Set[Tuple[str, str, str]] = set()

    # 1. Live hyprctl binds -j (most authoritative when running)
    rc, out = _run_cmd(["hyprctl", "binds", "-j"])
    if rc == 0 and out:
        try:
            raw_binds = json.loads(out)
            if isinstance(raw_binds, list):
                for b in raw_binds:
                    modmask = b.get("modmask", 0)
                    mods = _decode_modmask(int(modmask)) if isinstance(modmask, int) else str(modmask)
                    key = str(b.get("key", "")).strip()
                    disp = str(b.get("dispatcher", "")).strip()
                    arg = str(b.get("arg", "")).strip()
                    desc = str(b.get("description", "")).strip()
                    combo = f"{mods} + {key}" if mods else key
                    action = f"{disp} {arg}".strip()
                    sig = (combo, disp, arg)
                    if combo and action and sig not in seen_binds:
                        seen_binds.add(sig)
                        hypr_binds.append({
                            "combo": combo,
                            "action": action,
                            "description": desc,
                            "source": "hyprctl_live",
                        })
        except Exception:
            pass

    # 2. Static ~/.config/hypr/**/*.conf parsing (variables, comments, and fallback when headless)
    hypr_conf = config_dir / "hypr" / "hyprland.conf"
    hypr_files: List[Path] = []
    if hypr_conf.is_file():
        hypr_files = _resolve_hypr_includes(hypr_conf)
    elif (config_dir / "hypr").is_dir():
        hypr_files = sorted((config_dir / "hypr").rglob("*.conf"))[:35]

    for fpath in hypr_files:
        text = _read_text_safe(fpath, max_bytes=128_000)
        for line in text.splitlines():
            stripped = line.strip()
            if not stripped or stripped.startswith("#"):
                continue
            comment = ""
            if "#" in stripped:
                code_part, comment = stripped.split("#", 1)
                comment = comment.strip()
            else:
                code_part = stripped
            code_part = code_part.strip()

            # Variable assignment: $mainMod = SUPER
            var_match = re.match(r"^\$([A-Za-z0-9_]+)\s*=\s*(.+)$", code_part)
            if var_match:
                vname, vval = var_match.group(1), var_match.group(2).strip()
                hypr_vars[vname] = _substitute_hypr_vars(vval, hypr_vars)
                continue

            # Bind lines: bind = ..., bindd = ..., binde = ..., bindm = ..., bindl = ...
            bind_match = re.match(r"^(bind[a-z]*)\s*=\s*(.+)$", code_part)
            if bind_match:
                bind_kind = bind_match.group(1)
                parts = [p.strip() for p in bind_match.group(2).split(",")]
                if bind_kind == "bindd" and len(parts) >= 5:
                    mods_raw, key_raw, desc_raw, disp = parts[0], parts[1], parts[2], parts[3]
                    arg_raw = ",".join(parts[4:]).strip()
                    comment = comment or desc_raw
                elif len(parts) >= 3:
                    mods_raw, key_raw, disp = parts[0], parts[1], parts[2]
                    arg_raw = ",".join(parts[3:]).strip() if len(parts) > 3 else ""
                else:
                    continue

                mods = _substitute_hypr_vars(mods_raw, hypr_vars)
                key = _substitute_hypr_vars(key_raw, hypr_vars)
                arg = _substitute_hypr_vars(arg_raw, hypr_vars)
                combo = f"{mods} + {key}".strip(" +") if mods else key
                action = f"{disp} {arg}".strip()
                sig = (combo, disp, arg)
                if sig not in seen_binds and len(hypr_binds) < 200:
                    seen_binds.add(sig)
                    hypr_binds.append({
                        "combo": combo,
                        "action": action,
                        "description": comment,
                        "source": fpath.name,
                    })

    # 3. Kitty bindings
    kitty_binds: List[Dict[str, str]] = []
    kitty_conf = config_dir / "kitty" / "kitty.conf"
    if kitty_conf.is_file():
        for line in _read_text_safe(kitty_conf, max_bytes=65_536).splitlines():
            stripped = line.strip()
            if stripped.startswith("map "):
                parts = stripped[4:].strip().split(None, 1)
                if len(parts) == 2 and len(kitty_binds) < 80:
                    kitty_binds.append({"combo": parts[0], "action": parts[1]})

    # 4. Zsh aliases & keybindings (secret-filtered)
    zsh_aliases: List[Dict[str, str]] = []
    zsh_bindkeys: List[Dict[str, str]] = []
    for zfile in (home / ".zshrc", home / ".zsh_aliases", config_dir / "zsh" / "aliases.zsh"):
        if not zfile.is_file():
            continue
        for line in _read_text_safe(zfile, max_bytes=65_536).splitlines():
            stripped = line.strip()
            if not stripped or stripped.startswith("#") or _SENSITIVE_LINE_RE.search(stripped):
                continue
            alias_m = re.match(r"^alias\s+([A-Za-z0-9_.:-]+)\s*=\s*['\"]?(.+?)['\"]?$", stripped)
            if alias_m and len(zsh_aliases) < 100:
                zsh_aliases.append({"alias": alias_m.group(1), "command": alias_m.group(2)})
            elif stripped.startswith("bindkey ") and len(zsh_bindkeys) < 50:
                zsh_bindkeys.append({"rule": stripped})

    # 5. Tmux bindings
    tmux_binds: List[str] = []
    tmux_conf = home / ".tmux.conf"
    if tmux_conf.is_file():
        for line in _read_text_safe(tmux_conf, max_bytes=32_768).splitlines():
            stripped = line.strip()
            if stripped.startswith(("bind ", "bind-key ", "set -g prefix", "set-option -g prefix")):
                tmux_binds.append(stripped)

    # 6. DMS / DankMaterialShell keybinds or settings files
    dms_configs: List[str] = []
    for dms_dir_name in ("dms", "DankMaterialShell", "quickshell"):
        ddir = config_dir / dms_dir_name
        if ddir.is_dir():
            for child in sorted(ddir.rglob("*"))[:40]:
                if child.is_file() and child.suffix in (".json", ".qml", ".conf", ".toml", ".yaml"):
                    dms_configs.append(str(child.relative_to(home)))

    return {
        "hypr_variables": hypr_vars,
        "hypr_bindings": hypr_binds,
        "kitty_bindings": kitty_binds,
        "zsh_aliases": zsh_aliases,
        "zsh_bindkeys": zsh_bindkeys,
        "tmux_bindings": tmux_binds,
        "dms_config_files": dms_configs,
    }


def _decode_modmask(modmask: int) -> str:
    flags = [
        (64, "SUPER"),
        (8, "ALT"),
        (4, "CTRL"),
        (1, "SHIFT"),
        (2, "CAPS"),
    ]
    mods = [label for bit, label in flags if modmask & bit]
    return "+".join(mods)


def _classify_directory(path: Path) -> Dict[str, Any]:
    """Infers the purpose, project stack, and summary of a single directory."""
    name = path.name
    entry: Dict[str, Any] = {
        "path": str(path),
        "name": name,
        "category": "general",
        "purpose": "",
        "stack": [],
    }

    try:
        children = list(path.iterdir())
    except Exception:
        entry["purpose"] = "unreadable directory"
        return entry

    child_names = {c.name for c in children}
    dir_count = sum(1 for c in children if c.is_dir() and not c.name.startswith("."))
    file_count = sum(1 for c in children if c.is_file())
    entry["items"] = f"{dir_count} dirs, {file_count} files"

    stack: List[str] = []
    if ".git" in child_names:
        stack.append("git")
    if "go.mod" in child_names:
        stack.append("Go")
    if "pyproject.toml" in child_names or "requirements.txt" in child_names or "setup.py" in child_names:
        stack.append("Python")
    if "package.json" in child_names:
        stack.append("Node/TS")
    if "Cargo.toml" in child_names:
        stack.append("Rust")
    if "CMakeLists.txt" in child_names or "Makefile" in child_names:
        stack.append("C/C++/Make")
    if "Dockerfile" in child_names or "docker-compose.yml" in child_names:
        stack.append("Docker")
    if any(n.endswith(".qml") for n in child_names):
        stack.append("QML/Quickshell")
    if any(n.endswith(".conf") for n in child_names):
        stack.append("Config")

    entry["stack"] = stack

    # Extract concise description from README or package.json if present
    hint = ""
    for readme_name in ("README.md", "README.txt", "readme.md"):
        if readme_name in child_names:
            text = _read_text_safe(path / readme_name, max_bytes=4096)
            title = ""
            desc = ""
            for raw in text.splitlines():
                stripped = raw.strip()
                if not stripped or stripped.startswith(("![", "[![", "---", "===")):
                    continue
                if stripped.startswith("#"):
                    if not title:
                        title = stripped.lstrip("#").strip()
                    continue
                if not desc and len(stripped) > 8:
                    desc = stripped[:140]
                    break
            if title and desc:
                hint = f"{title}: {desc}"
            else:
                hint = desc or title
            if hint:
                break

    if not hint and "package.json" in child_names:
        pkg_text = _read_text_safe(path / "package.json", max_bytes=8192)
        try:
            pkg = json.loads(pkg_text)
            if isinstance(pkg.get("description"), str) and pkg["description"].strip():
                hint = pkg["description"].strip()[:140]
        except Exception:
            pass

    lower = name.lower()
    if stack and any(s in stack for s in ("Go", "Python", "Node/TS", "Rust", "C/C++/Make")):
        entry["category"] = "code_project"
        entry["purpose"] = hint or f"{'/'.join(s for s in stack if s != 'git')} project"
    elif lower in ("project_linux", "projects", "code", "dev", "workspace", "repos", "src"):
        entry["category"] = "projects_hub"
        entry["purpose"] = hint or "Software development & workspace root"
    elif lower in ("downloads", "documents", "desktop", "pictures", "videos", "music"):
        entry["category"] = "user_data"
        entry["purpose"] = hint or f"Standard XDG user {lower} folder"
    elif lower in ("hypr", "dms", "dankmaterialshell", "quickshell", "kitty", "zsh", "nvim", "tmux", "waybar"):
        entry["category"] = "desktop_config"
        entry["purpose"] = hint or f"Configuration directory for {name}"
    elif ".obsidian" in child_names or "notes" in lower or "obsidian" in lower:
        entry["category"] = "notes_knowledge"
        entry["purpose"] = hint or "Markdown notes / Obsidian knowledge base"
    else:
        entry["purpose"] = hint or f"Directory ({entry['items']})"

    return entry


def scan_directories(
    home_dir: Optional[Path] = None,
    extra_roots: Optional[Sequence[str]] = None,
    max_entries_per_root: int = 35,
) -> Dict[str, Any]:
    """Scans key home, project, workspace, and config directories to map folder purposes."""
    home = home_dir or Path.home()
    roots_to_scan: List[Tuple[str, Path]] = [("Home ($HOME)", home)]

    # Common project hubs
    for cand in ("Project_Linux", "Projects", "projects", "Code", "code", "dev", "Work", "Notes", "Scripts"):
        p = home / cand
        if p.is_dir():
            roots_to_scan.append((f"User Hub ({cand})", p))

    # Configured workspace/notes/memory dirs from config/system.json
    try:
        from src.agents.factory import load_system_config
        cfg = load_system_config()
        for key in ("workspace_dir", "notes_dir", "memory_dir"):
            val = cfg.get(key)
            if val:
                p = Path(os.path.expanduser(os.path.expandvars(str(val)))).resolve()
                if p.is_dir() and all(existing != p for _, existing in roots_to_scan):
                    roots_to_scan.append((f"Configured ({key})", p))
    except Exception:
        pass

    if (home / ".config").is_dir():
        roots_to_scan.append(("Config (~/.config)", home / ".config"))

    if extra_roots:
        for raw in extra_roots:
            p = Path(os.path.expanduser(os.path.expandvars(raw))).resolve()
            if p.is_dir() and all(existing != p for _, existing in roots_to_scan):
                roots_to_scan.append((f"Custom ({p.name})", p))

    sections: List[Dict[str, Any]] = []
    for label, root_path in roots_to_scan:
        entries: List[Dict[str, Any]] = []
        try:
            children = sorted(
                (c for c in root_path.iterdir() if c.is_dir() and c.name not in _SKIP_DIR_NAMES),
                key=lambda p: p.name.lower(),
            )
            # For $HOME, skip hidden dotfiles except key ones (.config, .local)
            if root_path == home:
                children = [c for c in children if not c.name.startswith(".") or c.name in (".config", ".local")]
            for child in children[:max_entries_per_root]:
                entries.append(_classify_directory(child))
        except Exception:
            pass
        sections.append({
            "label": label,
            "root": str(root_path),
            "folders": entries,
        })

    return {"roots": sections}


def _parse_desktop_file(path: Path) -> Optional[Dict[str, str]]:
    text = _read_text_safe(path, max_bytes=8192)
    if not text or "[Desktop Entry]" not in text:
        return None
    name = ""
    categories = ""
    no_display = False
    entry_type = ""
    for line in text.splitlines():
        stripped = line.strip()
        if stripped.startswith("[") and stripped != "[Desktop Entry]":
            break
        if stripped.startswith("Name=") and not name:
            name = stripped.split("=", 1)[1].strip()
        elif stripped.startswith("Categories="):
            categories = stripped.split("=", 1)[1].strip()
        elif stripped.startswith("NoDisplay=true"):
            no_display = True
        elif stripped.startswith("Type="):
            entry_type = stripped.split("=", 1)[1].strip()
    if no_display or not name or (entry_type and entry_type != "Application"):
        return None
    return {"name": name, "categories": categories, "desktop_id": path.name}


def scan_apps_and_usage(home_dir: Optional[Path] = None) -> Dict[str, Any]:
    """Discovers default apps, GUI applications, running windows/services, packages, and top CLI commands."""
    home = home_dir or Path.home()

    # 1. Default MIME handlers
    defaults: Dict[str, str] = {}
    for label, mime in (
        ("browser", "x-scheme-handler/https"),
        ("file_manager", "inode/directory"),
        ("pdf_viewer", "application/pdf"),
        ("text_editor", "text/plain"),
        ("image_viewer", "image/png"),
    ):
        rc, out = _run_cmd(["xdg-mime", "query", "default", mime])
        if rc == 0 and out:
            defaults[label] = out.strip()

    # 2. Running GUI windows (Hyprland)
    active_windows: List[str] = []
    rc, out = _run_cmd(["hyprctl", "clients", "-j"])
    if rc == 0 and out:
        try:
            clients = json.loads(out)
            if isinstance(clients, list):
                seen_cls: Set[str] = set()
                for c in clients:
                    cls = str(c.get("class") or c.get("initialClass") or "").strip()
                    if cls and cls not in seen_cls:
                        seen_cls.add(cls)
                        active_windows.append(cls)
        except Exception:
            pass

    # 3. Enabled user systemd services
    user_services: List[str] = []
    rc, out = _run_cmd(["systemctl", "--user", "list-unit-files", "--state=enabled", "--no-pager", "--no-legend"])
    if rc == 0 and out:
        for line in out.splitlines()[:30]:
            unit = line.split()[0].strip() if line.split() else ""
            if unit:
                user_services.append(unit)

    # 4. Desktop apps
    desktop_dirs = [
        home / ".local" / "share" / "applications",
        Path("/usr/share/applications"),
    ]
    categorized_apps: Dict[str, List[str]] = {
        "Browsers & Network": [],
        "Development & Terminals": [],
        "Productivity & Office": [],
        "Media & Graphics": [],
        "System & Utilities": [],
        "Other": [],
    }
    seen_app_names: Set[str] = set()
    for ddir in desktop_dirs:
        if not ddir.is_dir():
            continue
        for fpath in sorted(ddir.glob("*.desktop")):
            parsed = _parse_desktop_file(fpath)
            if not parsed:
                continue
            app_name = parsed["name"]
            if app_name in seen_app_names:
                continue
            seen_app_names.add(app_name)
            cats = parsed["categories"].lower()
            if any(k in cats for k in ("webbrowser", "network", "email", "instantmessaging")):
                bucket = "Browsers & Network"
            elif any(k in cats for k in ("development", "terminalemulator", "ide")):
                bucket = "Development & Terminals"
            elif any(k in cats for k in ("office", "texteditor", "education")):
                bucket = "Productivity & Office"
            elif any(k in cats for k in ("audiovideo", "audio", "video", "graphics")):
                bucket = "Media & Graphics"
            elif any(k in cats for k in ("system", "settings", "utility", "filemanager")):
                bucket = "System & Utilities"
            else:
                bucket = "Other"
            if len(categorized_apps[bucket]) < 25:
                categorized_apps[bucket].append(app_name)

    # 5. Explicitly installed packages (Arch/CachyOS pacman or Flatpak)
    explicit_packages: List[str] = []
    aur_packages: List[str] = []
    rc, out = _run_cmd(["pacman", "-Qeq"])
    if rc == 0 and out:
        explicit_packages = [p.strip() for p in out.splitlines() if p.strip()]
    rc_m, out_m = _run_cmd(["pacman", "-Qmq"])
    if rc_m == 0 and out_m:
        aur_packages = [p.strip() for p in out_m.splitlines() if p.strip()]

    flatpak_apps: List[str] = []
    rc_f, out_f = _run_cmd(["flatpak", "list", "--app", "--columns=name"])
    if rc_f == 0 and out_f:
        flatpak_apps = [p.strip() for p in out_f.splitlines() if p.strip()]

    # 6. Top CLI habits (ONLY executable names, never arguments!)
    cmd_counter: Counter[str] = Counter()
    for hist_path in (home / ".zsh_history", home / ".bash_history"):
        text = _read_text_safe(hist_path, max_bytes=256_000)
        if not text:
            continue
        for raw_line in text.splitlines()[-2000:]:
            line = raw_line.strip()
            if line.startswith(": ") and ";" in line:
                line = line.split(";", 1)[1].strip()
            if not line:
                continue
            tokens = line.split()
            idx = 0
            while idx < len(tokens) and (tokens[idx] in ("sudo", "env", "time") or "=" in tokens[idx]):
                idx += 1
            if idx < len(tokens):
                cmd_name = Path(tokens[idx]).name
                if re.match(r"^[A-Za-z0-9._+-]{2,32}$", cmd_name):
                    cmd_counter[cmd_name] += 1

    top_cli = [{"command": cmd, "count": cnt} for cmd, cnt in cmd_counter.most_common(20)]

    return {
        "default_apps": defaults,
        "running_gui_windows": active_windows,
        "enabled_user_services": user_services,
        "desktop_apps_by_category": {k: v for k, v in categorized_apps.items() if v},
        "explicit_package_count": len(explicit_packages),
        "explicit_packages_sample": explicit_packages[:80],
        "aur_packages": aur_packages[:50],
        "flatpak_apps": flatpak_apps[:30],
        "top_cli_commands": top_cli,
    }


def format_system_info_markdown(sys_data: Dict[str, Any], apps_data: Dict[str, Any]) -> str:
    """Formats hardware, OS, desktop stack, and app profile into system_info.md."""
    stack = sys_data.get("desktop_stack", {})
    cpu = sys_data.get("cpu", {})
    lines = [
        "# System Information",
        "",
        f"_Last audited: {datetime.now().astimezone().isoformat(timespec='seconds')}_",
        "",
        "## Machine Specifications",
        f"- OS: {sys_data.get('os_name', 'Linux')}",
        f"- Kernel: {sys_data.get('kernel', 'unknown')}",
        f"- Host: {sys_data.get('user', 'user')}@{sys_data.get('hostname', 'localhost')}",
        f"- CPU: {cpu.get('model', 'unknown')} ({cpu.get('logical_cores', '?')} logical cores)",
        f"- Memory: {sys_data.get('ram_total_gb', 0)} GiB RAM (Swap: {sys_data.get('swap_total_gb', 0)} GiB)",
    ]

    gpus = sys_data.get("gpus") or []
    if gpus:
        lines.append(f"- GPU: {'; '.join(gpus)}")

    batteries = sys_data.get("batteries") or []
    if batteries:
        bat_str = ", ".join(f"{b['name']} {b['capacity']} ({b['status']})" for b in batteries)
        lines.append(f"- Battery: {bat_str}")

    if sys_data.get("audio_server"):
        lines.append(f"- Audio: {sys_data['audio_server']}")

    monitors = sys_data.get("monitors") or []
    if monitors:
        lines.extend(["", "## Displays"])
        for m in monitors:
            focused = " [focused]" if m.get("focused") else ""
            lines.append(
                f"- {m.get('name')}: {m.get('width')}x{m.get('height')}@{m.get('refreshRate')}Hz "
                f"(scale {m.get('scale')}, ws {m.get('activeWorkspace')}){focused}"
            )

    storage = sys_data.get("storage") or []
    if storage:
        lines.extend(["", "## Storage Mounts"])
        for st in storage:
            lines.append(f"- {st['mount']} ({st['fstype']}): {st['used']} / {st['size']} used ({st['avail']} free)")

    lines.extend([
        "",
        "## Desktop Stack & Terminal",
        f"- Window Manager: {stack.get('window_manager', 'unknown')} ({stack.get('display_server', 'unknown')})",
        f"- Desktop Shell / Bar: {', '.join(stack.get('desktop_shell_components') or ['none detected'])}",
        f"- Shell: {stack.get('shell', 'unknown')} (plugins: {', '.join(stack.get('shell_plugins') or ['standard'])})",
        f"- Terminal Emulator: {stack.get('terminal', 'unknown')}",
        f"- Preferred Editor: {stack.get('editor', 'unset')}",
        f"- CLI Power Tools: {', '.join(stack.get('available_cli_tools') or [])}",
    ])

    cfg_locs = stack.get("config_locations") or {}
    if cfg_locs:
        lines.extend(["", "## Key Config Paths"])
        for k, v in cfg_locs.items():
            lines.append(f"- {k}: `{v}`")

    defaults = apps_data.get("default_apps") or {}
    if defaults:
        lines.extend(["", "## Default Applications"])
        for role, desktop_id in defaults.items():
            lines.append(f"- {role}: `{desktop_id}`")

    running = apps_data.get("running_gui_windows") or []
    if running:
        lines.extend(["", "## Active GUI Windows (at audit time)", f"- {', '.join(running)}"])

    services = apps_data.get("enabled_user_services") or []
    if services:
        lines.extend(["", "## Enabled User Services", f"- {', '.join(services[:20])}"])

    by_cat = apps_data.get("desktop_apps_by_category") or {}
    if by_cat:
        lines.extend(["", "## Installed Desktop Applications"])
        for cat, apps in by_cat.items():
            lines.append(f"- {cat}: {', '.join(apps)}")

    top_cli = apps_data.get("top_cli_commands") or []
    if top_cli:
        cli_str = ", ".join(f"{item['command']} ({item['count']})" for item in top_cli[:15])
        lines.extend(["", "## Frequent CLI Commands", f"- {cli_str}"])

    if apps_data.get("explicit_package_count"):
        lines.extend([
            "",
            "## Package Footprint",
            f"- Explicit packages: {apps_data['explicit_package_count']} (sample: {', '.join(apps_data.get('explicit_packages_sample', [])[:35])})",
        ])
        if apps_data.get("aur_packages"):
            lines.append(f"- AUR/Foreign packages: {', '.join(apps_data['aur_packages'][:25])}")
        if apps_data.get("flatpak_apps"):
            lines.append(f"- Flatpak apps: {', '.join(apps_data['flatpak_apps'])}")

    return "\n".join(lines).strip() + "\n"


def format_directories_markdown(dir_data: Dict[str, Any]) -> str:
    """Formats the scanned directory hierarchy into directories.md."""
    lines = [
        "# Directory Map (What Folder Is For What)",
        "",
        f"_Last audited: {datetime.now().astimezone().isoformat(timespec='seconds')}_",
    ]
    for root_block in dir_data.get("roots", []):
        lines.extend(["", f"## {root_block['label']} (`{root_block['root']}`)"])
        folders = root_block.get("folders") or []
        if not folders:
            lines.append("- (no accessible subdirectories)")
            continue
        for f in folders:
            stack_str = f" [{', '.join(f['stack'])}]" if f.get("stack") else ""
            lines.append(f"- `{f['path']}`{stack_str}: {f['purpose']}")
    return "\n".join(lines).strip() + "\n"


def format_bindings_markdown(bind_data: Dict[str, Any]) -> str:
    """Formats Hyprland, Kitty, Zsh, DMS, and Tmux bindings into bindings.md."""
    lines = [
        "# System Keybindings, Shortcuts & Aliases",
        "",
        f"_Last audited: {datetime.now().astimezone().isoformat(timespec='seconds')}_",
    ]

    hypr_vars = bind_data.get("hypr_variables") or {}
    if hypr_vars:
        lines.extend(["", "## Hyprland Variables"])
        for k, v in list(hypr_vars.items())[:25]:
            lines.append(f"- `${k}` = `{v}`")

    hypr_binds = bind_data.get("hypr_bindings") or []
    lines.extend(["", "## Hyprland Keybindings"])
    if hypr_binds:
        for b in hypr_binds[:120]:
            desc = f" — {b['description']}" if b.get("description") else ""
            lines.append(f"- `{b['combo']}` -> `{b['action']}`{desc}")
    else:
        lines.append("- (none detected)")

    kitty_binds = bind_data.get("kitty_bindings") or []
    if kitty_binds:
        lines.extend(["", "## Kitty Terminal Shortcuts"])
        for kb in kitty_binds[:50]:
            lines.append(f"- `{kb['combo']}` -> `{kb['action']}`")

    zsh_aliases = bind_data.get("zsh_aliases") or []
    if zsh_aliases:
        lines.extend(["", "## Zsh Aliases"])
        for al in zsh_aliases[:60]:
            lines.append(f"- `{al['alias']}` = `{al['command']}`")

    zsh_bindkeys = bind_data.get("zsh_bindkeys") or []
    if zsh_bindkeys:
        lines.extend(["", "## Zsh Keybindings"])
        for bk in zsh_bindkeys[:30]:
            lines.append(f"- `{bk['rule']}`")

    tmux_binds = bind_data.get("tmux_bindings") or []
    if tmux_binds:
        lines.extend(["", "## Tmux Keybindings"])
        for tb in tmux_binds[:30]:
            lines.append(f"- `{tb}`")

    dms_files = bind_data.get("dms_config_files") or []
    if dms_files:
        lines.extend(["", "## DMS / Quickshell Config Files"])
        for df in dms_files[:25]:
            lines.append(f"- `~/{df}`")

    return "\n".join(lines).strip() + "\n"


def generate_tailored_suggestions(
    sys_data: Dict[str, Any],
    dir_data: Dict[str, Any],
    apps_data: Dict[str, Any],
    bind_data: Dict[str, Any],
) -> List[str]:
    """Derives concrete, personalized PC-assistant suggestions from actual audit findings."""
    suggestions: List[str] = []
    stack = sys_data.get("desktop_stack", {})
    wm = str(stack.get("window_manager", "")).lower()
    shells = " ".join(stack.get("desktop_shell_components") or []).lower()
    term = str(stack.get("terminal", "")).lower()
    shell_name = str(stack.get("shell", "")).lower()
    os_name = str(sys_data.get("os_name", "")).lower()

    if "hyprland" in wm:
        suggestions.append(
            "Hyprland Workspace & Window Control: Ask me to focus/move/tile/float windows, switch workspaces, inspect monitor layouts, or reload Hyprland rules using your saved keybindings context."
        )
    if "dms" in shells or "dankmaterialshell" in shells or "quickshell" in shells:
        dms_files = bind_data.get("dms_config_files") or []
        hint = f" ({len(dms_files)} config files indexed)" if dms_files else ""
        suggestions.append(
            f"DMS Shell Inspection & Tweaks: I detected DankMaterialShell/Quickshell{hint}; I can inspect your DMS configs, bar modules, or themes before suggesting changes."
        )
    if term == "kitty" or "zsh" in shell_name:
        alias_cnt = len(bind_data.get("zsh_aliases") or [])
        suggestions.append(
            f"Kitty + Zsh + Tmux Workflow: With {term or 'terminal'} + {shell_name or 'shell'} ({alias_cnt} aliases mapped), I can launch headful tmux sessions, check logs, or run interactive CLI tools safely."
        )
    if "cachy" in os_name or apps_data.get("explicit_package_count"):
        suggestions.append(
            "CachyOS / System Health & Package Insights: Ask me to check disk usage, RAM/CPU/GPU thermals, failed systemd user units, or audit installed packages before updates (with confirmation before any package change)."
        )

    # Project hub suggestions
    for root in dir_data.get("roots", []):
        if "Hub" in root.get("label", "") and root.get("folders"):
            top_projects = [f["name"] for f in root["folders"][:5]]
            suggestions.append(
                f"Project Navigation ({root['root']}): I mapped {', '.join(top_projects)} — you can ask me by project name without typing full paths."
            )
            break

    # Storage alert if any mount >= 85%
    for st in sys_data.get("storage") or []:
        pct_str = st.get("use_pct", "").rstrip("%")
        if pct_str.isdigit() and int(pct_str) >= 85:
            suggestions.append(
                f"Disk Space Alert: `{st['mount']}` is at {st['use_pct']} usage ({st['avail']} free) — ask me to find large caches or cleanable files."
            )

    suggestions.append(
        "Personality & Expectations Calibration: Tell me your preferred autonomy level (what I can do immediately vs always ask first), favorite apps, and daily routines so I act like your tailored local operator."
    )
    return suggestions


def format_suggestions_markdown(suggestions: Sequence[str]) -> str:
    lines = [
        "# Suggested Workflows & Automations",
        "",
        f"_Generated: {datetime.now().astimezone().isoformat(timespec='seconds')}_",
        "",
        "## Actionable Capabilities for This System",
    ]
    for item in suggestions:
        lines.append(f"- {item}")
    return "\n".join(lines).strip() + "\n"


def _has_substantive_entries(text: str, section_name: Optional[str] = None) -> bool:
    """Checks whether markdown text (or a specific section) contains real user-recorded bullets or lines."""
    target_text = text
    if section_name:
        from src.memory.vault.section_editor import extract_section
        target_text = extract_section(text, section_name)
    cleaned = re.sub(r"<!--.*?-->", "", target_text, flags=re.DOTALL)
    for raw in cleaned.splitlines():
        line = raw.strip()
        if not line or line.startswith(("#", "_Last audited", "*Last audited")):
            continue
        if line.startswith(("-", "*", "•")) and len(line) > 3:
            return True
        if len(line) > 10:
            return True
    return False


def check_profile_and_audit_gaps(vault_dir: Optional[str] = None) -> Dict[str, Any]:
    """Checks completeness of profile, rules, devices, tech preferences, and system audit vault files."""
    vault = VaultManager(vault_dir)
    profile_text = vault.get_optional_markdown("profile.md")
    rules_text = vault.get_optional_markdown("rules.md")
    devices_text = vault.get_optional_markdown("devices.md")
    tech_pref_text = vault.get_optional_markdown("tech_preferences.md")
    workflows_text = vault.get_optional_markdown("workflows.md")
    sys_text = vault.get_optional_markdown("system_info.md")
    dirs_text = vault.get_optional_markdown("directories.md")
    binds_text = vault.get_optional_markdown("bindings.md")

    gaps: List[str] = []
    lower_prof = profile_text.lower()
    if not profile_text or "- name: user" in lower_prof or "## identity" not in lower_prof:
        gaps.append("User identity (name / preferred handle)")
    if "personality" not in lower_prof and "communication" not in lower_prof:
        gaps.append("Personality & communication style")
    if "expectation" not in lower_prof and "requirement" not in lower_prof:
        gaps.append("Requirements & expectations for how the assistant handles your PC")
    if "confirmation" not in (lower_prof + rules_text.lower()) and "autonom" not in (lower_prof + rules_text.lower()):
        gaps.append("Autonomy vs confirmation boundaries (what needs permission vs what runs directly)")

    has_devices = _has_substantive_entries(devices_text, "Mobile & Tablets") or _has_substantive_entries(devices_text, "Secondary Machines & Homelab / Servers")
    if not has_devices:
        gaps.append("Other devices inventory (phones, tablets, secondary machines, homelab in devices.md)")

    has_tech = _has_substantive_entries(tech_pref_text, "Languages & Runtimes") or _has_substantive_entries(tech_pref_text, "Package Managers & CLI Tools")
    if not has_tech:
        gaps.append("Technical preferences (languages, package managers, tools in tech_preferences.md)")

    if "last audited:" not in sys_text.lower():
        gaps.append("Full hardware & OS/desktop stack audit (system_info.md)")
    if not dirs_text:
        gaps.append("Annotated directory map (directories.md)")
    if not binds_text:
        gaps.append("Keybindings & shell aliases map (bindings.md)")

    return {
        "vault_dir": str(vault.root_dir),
        "has_system_audit": "last audited:" in sys_text.lower(),
        "has_directory_map": bool(dirs_text),
        "has_bindings_map": bool(binds_text),
        "has_devices_inventory": has_devices,
        "has_tech_preferences": has_tech,
        "has_personality_and_expectations": ("personality" in lower_prof and "expectation" in lower_prof),
        "gaps": gaps,
        "ready": len(gaps) == 0,
    }


def generate_curiosity_questions(
    vault_dir: Optional[str] = None,
    max_questions: int = 5,
) -> List[Dict[str, Any]]:
    """Analyzes vault completeness and audited system context to generate prioritized curiosity discovery questions."""
    vault = VaultManager(vault_dir)
    profile_text = vault.get_optional_markdown("profile.md")
    devices_text = vault.get_optional_markdown("devices.md")
    tech_pref_text = vault.get_optional_markdown("tech_preferences.md")
    workflows_text = vault.get_optional_markdown("workflows.md")
    sys_text = vault.get_optional_markdown("system_info.md")
    binds_text = vault.get_optional_markdown("bindings.md")

    questions: List[Dict[str, Any]] = []

    # 1. Device Ecosystem Questions
    has_mobile = _has_substantive_entries(devices_text, "Mobile & Tablets")
    has_secondary = _has_substantive_entries(devices_text, "Secondary Machines & Homelab / Servers")

    if not has_mobile:
        hint = ""
        if "scrcpy" in sys_text.lower() or "android-tools" in sys_text.lower():
            hint = " (I noticed `scrcpy` and `android-tools` are installed on your machine)"
        elif "localsend" in sys_text.lower():
            hint = " (I noticed LocalSend is installed for local file sharing)"
        questions.append({
            "id": "devices_mobile",
            "category": "devices",
            "target_file": "devices.md",
            "target_section": "Mobile & Tablets",
            "priority": "HIGH",
            "question": f"What mobile phone or tablet do you use{hint}? (e.g. Android model, iPhone, iPad)",
            "context": "Knowing your mobile devices allows the assistant to tailor local transfers (LocalSend/scrcpy), notification bridging, and media workflows.",
        })

    if not has_secondary:
        questions.append({
            "id": "devices_secondary",
            "category": "devices",
            "target_file": "devices.md",
            "target_section": "Secondary Machines & Homelab / Servers",
            "priority": "MEDIUM",
            "question": "Do you use any other computers, secondary laptops, homelab servers, or SBCs (like a Raspberry Pi or cloud VPS)?",
            "context": "Helps the assistant understand your cross-machine environment, SSH targets, and remote backup destinations.",
        })

    # 2. Tech Preferences Questions
    has_lang_pref = _has_substantive_entries(tech_pref_text, "Languages & Runtimes")
    has_pkg_pref = _has_substantive_entries(tech_pref_text, "Package Managers & CLI Tools")

    if not has_lang_pref:
        questions.append({
            "id": "tech_languages",
            "category": "tech_preferences",
            "target_file": "tech_preferences.md",
            "target_section": "Languages & Runtimes",
            "priority": "HIGH",
            "question": "What are your preferred programming languages and tech stacks for backend projects vs quick automation scripts?",
            "context": "Ensures any code, scripts, or project templates the assistant generates match your preferred stack rather than generic defaults.",
        })

    if not has_pkg_pref:
        questions.append({
            "id": "tech_package_managers",
            "category": "tech_preferences",
            "target_file": "tech_preferences.md",
            "target_section": "Package Managers & CLI Tools",
            "priority": "MEDIUM",
            "question": "Which package managers do you prefer to use for system and project dependencies? (e.g., paru vs pacman, uv vs pip, pnpm vs npm)",
            "context": "Prevents installing dependencies using the wrong package manager or messing up system environments.",
        })

    # 3. Autonomy Boundaries & Expectations
    lower_prof = profile_text.lower()
    has_autonomy = "autonom" in lower_prof or "confirmation" in lower_prof or "ask first" in lower_prof
    if not has_autonomy or "- name: user" in lower_prof:
        questions.append({
            "id": "expectations_autonomy",
            "category": "profile",
            "target_file": "profile.md",
            "target_section": "Requirements and Expectations",
            "priority": "HIGH",
            "question": "What is your preferred autonomy boundary? (e.g., run read-only tasks and safe reversible edits automatically, but confirm before destructive commands or package removals)",
            "context": "Defines exactly when the assistant should act autonomously like Claude Code vs pausing for your explicit confirmation.",
        })

    # 4. Workflows & Daily Habits
    has_wf = _has_substantive_entries(workflows_text)
    if not has_wf:
        hint = ""
        if "hotspot_on" in binds_text:
            hint = " (I noticed you have custom aliases like `hotspot_on` for 'OhhhhMarr' and `dim_bright`/`movie_bright`)"
        questions.append({
            "id": "workflows_routines",
            "category": "workflows",
            "target_file": "workflows.md",
            "target_section": "Daily Rituals & Startup",
            "priority": "LOW",
            "question": f"Do you have regular daily rituals or startup routines you would like me to automate{hint}?",
            "context": "Allows creating 1-command startup sequences, display configurations, or workspace layouts.",
        })

    return questions[:max_questions]


def record_curiosity_fact(
    category: str,
    section: str,
    content: str,
    key: Optional[str] = None,
    vault_dir: Optional[str] = None,
) -> Dict[str, Any]:
    """Dynamically creates or updates an entry under any category file in the Memory Vault."""
    vault = VaultManager(vault_dir)
    res = vault.record_dynamic_fact(category=category, section=section, content=content, key=key)
    return {
        "status": "success",
        "category": category,
        "section": section,
        "key": key,
        "content": content,
        "vault_message": res,
    }


def run_full_system_audit(
    vault_dir: Optional[str] = None,
    save_to_vault: bool = True,
    extra_roots: Optional[Sequence[str]] = None,
) -> Dict[str, Any]:
    """Executes complete read-only system audit and persists curated markdown into the Memory Vault."""
    sys_data = scan_hardware_and_os()
    dir_data = scan_directories(extra_roots=extra_roots)
    apps_data = scan_apps_and_usage()
    bind_data = scan_bindings()
    suggestions = generate_tailored_suggestions(sys_data, dir_data, apps_data, bind_data)

    sys_md = format_system_info_markdown(sys_data, apps_data)
    dirs_md = format_directories_markdown(dir_data)
    binds_md = format_bindings_markdown(bind_data)
    sugg_md = format_suggestions_markdown(suggestions)

    saved_files: List[str] = []
    vault_root = ""
    if save_to_vault:
        vault = VaultManager(vault_dir)
        vault_root = str(vault.root_dir)
        file_specs = [
            ("system_info.md", "Hardware specs, OS/desktop stack, shell/terminal setup, default apps, and installed software.", sys_md),
            ("directories.md", "Annotated map of user directories, project repositories, and config folders.", dirs_md),
            ("bindings.md", "Keybindings, window manager shortcuts, terminal bindings, and shell aliases.", binds_md),
            ("suggestions.md", "Tailored workflow suggestions and automation ideas discovered by Curiosity/Audit mode.", sugg_md),
        ]
        for rel_name, desc, content in file_specs:
            target = vault.root_dir / rel_name
            atomic_write_text(str(target), content)
            vault.indexer.register_entry(rel_name, desc)
            saved_files.append(str(target))

    gap_status = check_profile_and_audit_gaps(vault_dir)
    questions = generate_curiosity_questions(vault_dir)

    return {
        "vault_dir": vault_root or gap_status["vault_dir"],
        "saved_files": saved_files,
        "system": sys_data,
        "directories": dir_data,
        "apps": apps_data,
        "bindings": bind_data,
        "suggestions": suggestions,
        "gaps": gap_status["gaps"],
        "questions": questions,
    }
