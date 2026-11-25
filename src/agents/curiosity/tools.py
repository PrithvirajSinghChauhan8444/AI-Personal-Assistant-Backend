"""Tool definitions and local handlers for CuriosityAgent."""

from __future__ import annotations

import json
from typing import Any, Callable, Dict, List, Optional

from src.agents.contracts import ToolDefinition
from src.memory.curiosity import (
    check_profile_and_audit_gaps,
    generate_curiosity_questions,
    record_curiosity_fact,
    run_full_system_audit,
    scan_apps_and_usage,
    scan_bindings,
    scan_directories,
    scan_hardware_and_os,
)
from src.memory.tools.tool_definitions import LEGACY_MEMORY_TOOLS, VAULT_MEMORY_TOOLS


def _json_dump(data: Any) -> str:
    return json.dumps(data, indent=2, ensure_ascii=False)


def handle_curiosity_scan_system() -> str:
    return _json_dump(scan_hardware_and_os())


def handle_curiosity_scan_directories(
    extra_roots: Optional[List[str]] = None,
    max_entries_per_root: int = 35,
) -> str:
    return _json_dump(
        scan_directories(
            extra_roots=extra_roots,
            max_entries_per_root=max_entries_per_root,
        )
    )


def handle_curiosity_scan_apps() -> str:
    return _json_dump(scan_apps_and_usage())


def handle_curiosity_scan_bindings() -> str:
    return _json_dump(scan_bindings())


def handle_curiosity_save_audit(
    extra_roots: Optional[List[str]] = None,
    save_to_vault: bool = True,
) -> str:
    result = run_full_system_audit(
        save_to_vault=save_to_vault,
        extra_roots=extra_roots,
    )
    compact = {
        "vault_dir": result["vault_dir"],
        "saved_files": result["saved_files"],
        "os": result["system"].get("os_name"),
        "kernel": result["system"].get("kernel"),
        "cpu": result["system"].get("cpu"),
        "ram_total_gb": result["system"].get("ram_total_gb"),
        "gpus": result["system"].get("gpus"),
        "monitors": result["system"].get("monitors"),
        "desktop_stack": result["system"].get("desktop_stack"),
        "directories_scanned_roots": [
            {"label": r["label"], "root": r["root"], "folder_count": len(r["folders"])}
            for r in result["directories"].get("roots", [])
        ],
        "default_apps": result["apps"].get("default_apps"),
        "running_gui_windows": result["apps"].get("running_gui_windows"),
        "explicit_package_count": result["apps"].get("explicit_package_count"),
        "top_cli_commands": result["apps"].get("top_cli_commands", [])[:12],
        "bindings_summary": {
            "hypr_vars": len(result["bindings"].get("hypr_variables", {})),
            "hypr_bindings": len(result["bindings"].get("hypr_bindings", [])),
            "kitty_bindings": len(result["bindings"].get("kitty_bindings", [])),
            "zsh_aliases": len(result["bindings"].get("zsh_aliases", [])),
            "zsh_bindkeys": len(result["bindings"].get("zsh_bindkeys", [])),
            "tmux_bindings": len(result["bindings"].get("tmux_bindings", [])),
            "dms_config_files": len(result["bindings"].get("dms_config_files", [])),
        },
        "suggestions": result["suggestions"],
        "profile_gaps": result["gaps"],
        "questions": result.get("questions", []),
    }
    return _json_dump(compact)


def handle_curiosity_profile_gap_check() -> str:
    return _json_dump(check_profile_and_audit_gaps())


def handle_curiosity_get_questions(max_questions: int = 5) -> str:
    return _json_dump(generate_curiosity_questions(max_questions=max_questions))


def handle_curiosity_ask_question(
    question: str,
    category: str = "general",
    reason: Optional[str] = None,
    target_file: Optional[str] = None,
    target_section: Optional[str] = None,
) -> str:
    payload = {
        "status": "question_formulated",
        "question": question,
        "category": category,
        "reason": reason or "To calibrate assistant knowledge and save for future turns.",
        "target_file": target_file or f"{category}.md",
        "target_section": target_section or "Preferences",
        "action_required": "Present this question directly to the user in your response.",
    }
    return _json_dump(payload)


def handle_curiosity_remember_fact(
    category: str,
    section: str,
    content: str,
    key: Optional[str] = None,
) -> str:
    res = record_curiosity_fact(
        category=category,
        section=section,
        content=content,
        key=key,
    )
    return _json_dump(res)


CURIOSITY_LOCAL_TOOLS: List[ToolDefinition] = [
    ToolDefinition(
        name="curiosity_scan_system",
        category="curiosity",
        description="Read-only scan of OS/distro, hardware (CPU, RAM, GPU, disks, battery, monitors), and desktop stack (Hyprland, DMS, Zsh, Kitty, tmux, CLI tools).",
        risk="LOW",
        execution_domain="python_local",
        required_capability="curiosity",
        prompt_usage_tip="Use to inspect hardware, OS, desktop environment, shell, and terminal without modifying anything.",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="curiosity_scan_directories",
        category="curiosity",
        description="Read-only scan of $HOME, project hubs, ~/.config, and configured workspace paths to classify what each folder is for.",
        risk="LOW",
        execution_domain="python_local",
        required_capability="curiosity",
        prompt_usage_tip="Use to understand folder structure and project roles across the user's filesystem.",
        parameters={
            "type": "object",
            "properties": {
                "extra_roots": {
                    "type": "array",
                    "items": {"type": "string"},
                    "description": "Optional extra root directories to scan and classify.",
                },
                "max_entries_per_root": {
                    "type": "integer",
                    "description": "Maximum subdirectories to inspect per root (default: 35).",
                    "default": 35,
                },
            },
        },
    ),
    ToolDefinition(
        name="curiosity_scan_apps",
        category="curiosity",
        description="Read-only scan of default MIME apps, running GUI windows, enabled user services, desktop apps, packages, and top CLI command names.",
        risk="LOW",
        execution_domain="python_local",
        required_capability="curiosity",
        prompt_usage_tip="Use to learn what applications and CLI tools the user relies on.",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="curiosity_scan_bindings",
        category="curiosity",
        description="Read-only extraction of Hyprland keybindings (live hyprctl + config includes), Kitty shortcuts, Zsh aliases/bindkeys, DMS config files, and tmux bindings.",
        risk="LOW",
        execution_domain="python_local",
        required_capability="curiosity",
        prompt_usage_tip="Use to learn the user's keybindings, shortcuts, and shell aliases.",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="curiosity_save_audit",
        category="curiosity",
        description="Runs the full read-only curiosity audit (system, directories, apps, bindings, suggestions) and saves system_info.md, directories.md, bindings.md, and suggestions.md to the Memory Vault.",
        risk="LOW",
        execution_domain="python_local",
        required_capability="memory",
        prompt_usage_tip="Use as the primary first step in Curiosity/Audit mode to discover and persist complete system knowledge.",
        parameters={
            "type": "object",
            "properties": {
                "extra_roots": {
                    "type": "array",
                    "items": {"type": "string"},
                    "description": "Optional additional directory paths to include in the directory audit.",
                },
                "save_to_vault": {
                    "type": "boolean",
                    "description": "Whether to persist formatted markdown into the Memory Vault (default: true).",
                    "default": True,
                },
            },
        },
    ),
    ToolDefinition(
        name="curiosity_profile_gap_check",
        category="curiosity",
        description="Checks Memory Vault completeness and lists missing personality, requirement, expectation, or system audit items.",
        risk="LOW",
        execution_domain="python_local",
        required_capability="memory",
        prompt_usage_tip="Use to decide what targeted curiosity questions to ask the user.",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="curiosity_get_questions",
        category="curiosity",
        description="Generates prioritized discovery and calibration questions based on gaps in devices, tech preferences, workflows, and expectations.",
        risk="LOW",
        execution_domain="python_local",
        required_capability="curiosity",
        prompt_usage_tip="Use to retrieve sharp, high-value questions tailored to the user's uncataloged hardware and preferences.",
        parameters={
            "type": "object",
            "properties": {
                "max_questions": {
                    "type": "integer",
                    "description": "Maximum number of prioritized questions to return (default: 5).",
                    "default": 5,
                },
            },
        },
    ),
    ToolDefinition(
        name="curiosity_ask_question",
        category="curiosity",
        description="Formulates and logs a focused curiosity/calibration question to present to the user about their devices, tech preferences, or workflows.",
        risk="LOW",
        execution_domain="python_local",
        required_capability="curiosity",
        prompt_usage_tip="Use when you need to ask the user about an uncataloged device, unclear tech preference, or workflow habit.",
        parameters={
            "type": "object",
            "properties": {
                "question": {
                    "type": "string",
                    "description": "The exact question to ask the user.",
                },
                "category": {
                    "type": "string",
                    "description": "Category being explored (e.g. 'devices', 'tech_preferences', 'workflows', 'expectations').",
                    "default": "general",
                },
                "reason": {
                    "type": "string",
                    "description": "Why this fact is worth remembering for future turns.",
                },
                "target_file": {
                    "type": "string",
                    "description": "Target vault file to persist once answered (e.g. 'devices.md', 'tech_preferences.md').",
                },
                "target_section": {
                    "type": "string",
                    "description": "Target section header to update.",
                },
            },
            "required": ["question"],
        },
    ),
    ToolDefinition(
        name="curiosity_remember_fact",
        category="curiosity",
        description="Records a discovered or user-provided fact into a dynamic category file in the Memory Vault (e.g. devices.md, tech_preferences.md, workflows.md, or custom category).",
        risk="LOW",
        execution_domain="python_local",
        required_capability="memory",
        prompt_usage_tip="Use immediately when the user shares details about other devices, tech preferences, routines, or rules.",
        parameters={
            "type": "object",
            "properties": {
                "category": {
                    "type": "string",
                    "description": "Category name or file stem (e.g. 'devices', 'tech_preferences', 'workflows', 'profile', or any dynamic category).",
                },
                "section": {
                    "type": "string",
                    "description": "Section header (e.g. 'Mobile & Tablets', 'Languages & Runtimes', 'Secondary Machines').",
                },
                "content": {
                    "type": "string",
                    "description": "Fact or markdown bullet to record.",
                },
                "key": {
                    "type": "string",
                    "description": "Optional unique key or item label to update in-place.",
                },
            },
            "required": ["category", "section", "content"],
        },
    ),
]

CURIOSITY_READONLY_GO_TOOLS: List[ToolDefinition] = [
    ToolDefinition(
        name="fs_list",
        category="filesystem",
        description="Lists files and directories with sizes and timestamps for deeper inspection.",
        risk="LOW",
        execution_domain="go_native",
        required_capability="fs_read",
        parameters={
            "type": "object",
            "properties": {
                "path": {"type": "string", "description": "Directory path to list"},
                "recursive": {"type": "boolean", "description": "Recursively traverse subdirectories"},
                "max_depth": {"type": "integer", "description": "Maximum recursion depth (default: 2)"},
            },
        },
    ),
    ToolDefinition(
        name="fs_read",
        category="filesystem",
        description="Reads UTF-8 text from non-sensitive config or documentation files.",
        risk="LOW",
        execution_domain="go_native",
        required_capability="fs_read",
        parameters={
            "type": "object",
            "properties": {
                "path": {"type": "string", "description": "File path to read"},
                "start_line": {"type": "integer", "description": "1-based start line"},
                "end_line": {"type": "integer", "description": "1-based end line"},
            },
            "required": ["path"],
        },
    ),
    ToolDefinition(
        name="fs_ripgrep",
        category="filesystem",
        description="Searches text/config files for specific patterns.",
        risk="LOW",
        execution_domain="go_native",
        required_capability="fs_read",
        parameters={
            "type": "object",
            "properties": {
                "query": {"type": "string", "description": "Regex or text string to search for"},
                "path": {"type": "string", "description": "Directory or file path to search"},
            },
            "required": ["query"],
        },
    ),
    ToolDefinition(
        name="hypr_get_clients",
        category="hyprland",
        description="Lists all open client windows across all workspaces in Hyprland.",
        risk="LOW",
        execution_domain="go_native",
        required_capability="hyprland",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="hypr_get_monitors",
        category="hyprland",
        description="Lists connected monitors, resolutions, refresh rates, and active workspaces.",
        risk="LOW",
        execution_domain="go_native",
        required_capability="hyprland",
        parameters={"type": "object", "properties": {}},
    ),
    ToolDefinition(
        name="hypr_get_workspaces",
        category="hyprland",
        description="Lists all active Hyprland workspaces.",
        risk="LOW",
        execution_domain="go_native",
        required_capability="hyprland",
        parameters={"type": "object", "properties": {}},
    ),
]

_CURIOSITY_MEMORY_NAMES = {"memory_store_fact", "memory_search"}
_SELECTED_LEGACY_MEMORY = [t for t in LEGACY_MEMORY_TOOLS if t.name in _CURIOSITY_MEMORY_NAMES]

CURIOSITY_TOOLS: List[ToolDefinition] = (
    list(CURIOSITY_LOCAL_TOOLS)
    + list(VAULT_MEMORY_TOOLS)
    + _SELECTED_LEGACY_MEMORY
    + list(CURIOSITY_READONLY_GO_TOOLS)
)


def get_curiosity_local_handlers() -> Dict[str, Callable[..., Any]]:
    """Returns Python-local callable handlers for CuriosityAgent."""
    return {
        "curiosity_scan_system": handle_curiosity_scan_system,
        "curiosity_scan_directories": handle_curiosity_scan_directories,
        "curiosity_scan_apps": handle_curiosity_scan_apps,
        "curiosity_scan_bindings": handle_curiosity_scan_bindings,
        "curiosity_save_audit": handle_curiosity_save_audit,
        "curiosity_profile_gap_check": handle_curiosity_profile_gap_check,
        "curiosity_get_questions": handle_curiosity_get_questions,
        "curiosity_ask_question": handle_curiosity_ask_question,
        "curiosity_remember_fact": handle_curiosity_remember_fact,
    }
