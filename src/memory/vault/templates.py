"""Default templates and constants for Markdown Knowledge Vault."""

DEFAULT_INDEX_MD = """# Memory Vault Index

- [profile.md]: User identity, personality, requirements, expectations, and communication style.
- [rules.md]: Behavioral rules, operational directives, and automation boundaries.
- [devices.md]: Device ecosystem, mobile/tablets, secondary PCs, homelab/servers, and peripherals.
- [tech_preferences.md]: Preferred languages, package managers, frameworks, architecture, and editor configs.
- [workflows.md]: Workflows, daily routines, network/hotspot habits, and workspace automations.
- [system_info.md]: Hardware specs, OS/desktop stack, shell/terminal setup, default apps, and installed software.
- [directories.md]: Annotated map of user directories, project repositories, and config folders.
- [bindings.md]: Keybindings, window manager shortcuts, terminal bindings, and shell aliases.
- [suggestions.md]: Tailored workflow suggestions and automation ideas discovered by Curiosity/Audit mode.
- [downloads.md]: Index of files downloaded from Google Drive, Google Classroom, and Gmail.
"""

DEFAULT_PROFILE_MD = """# User Profile

## Identity
- Name: User
- Timezone: Asia/Kolkata

## Personality and Work Style
- Communication Style: Natural, plain-spoken, and collaborative—like a sharp human assistant (no stiff formality, corporate filler, or groveling).
- Role & Focus: Personal assistant & local PC workflow partner tailored to the user's real setup and preferences.

## Requirements and Expectations
- Actionability: Know what to do, where to do it, and how to do it on this system before acting, and naturally tailor advice and replies to the user's context.
- Safety & Confirmation: Proceed autonomously on read-only discovery and safe reversible tasks; confirm before destructive actions or external sends.

## Connected Accounts
- [primary, personal] user@gmail.com (google)

## Preferences and Rules
- Tone: Direct, grounded, conversational—match the user's energy without corporate stiffness or hollow apologies.
- Email Policy: Draft-first, always confirm before dispatch.
"""

DEFAULT_DEVICES_MD = """# Device Ecosystem & Hardware Inventory

## Primary Workstations
- Host PC: Current audited machine

## Mobile & Tablets
<!-- Record phones, tablets, Android/iOS devices, e-readers -->

## Secondary Machines & Homelab / Servers
<!-- Record laptops, secondary desktops, Raspberry Pis, home servers, cloud VPS -->

## Peripherals & Accessories
<!-- Record key peripherals, external monitors, DACs, keyboards, drawing tablets, gamepads -->

## Network & Connectivity
<!-- Record mobile hotspots, home routers, VPNs, remote access setups -->
"""

DEFAULT_TECH_PREFERENCES_MD = """# Technical Preferences & Standards

## Languages & Runtimes
<!-- Preferred programming languages, runtimes, versions -->

## Package Managers & CLI Tools
<!-- Preferred package managers (e.g. paru, pacman, uv, cargo, npm), preferred CLI power tools -->

## Frameworks & Architecture
<!-- Preferred backend/frontend frameworks, architecture patterns -->

## Editor & Terminal Setup
<!-- Preferred editor, configs, terminal multiplexer settings -->

## Cloud, AI & Deployment
<!-- Preferred LLM models, local vs cloud inference, Docker/container preferences -->

## Code Style & Testing
<!-- TDD vs test-after, formatting rules, commit styles -->
"""

DEFAULT_WORKFLOWS_MD = """# Workflows & Automation Routines

## Daily Rituals & Startup
<!-- Morning startup applications, night routines, focus modes -->

## Network & Hotspot Routines
<!-- Connection automation, fallback networks, hotspot toggles -->

## Display & Workspace Management
<!-- Window tiling rules, external monitor hotplug workflows, audio sinks -->

## Backup & Storage Routines
<!-- Backup targets, archive directories, cleanup preferences -->
"""

DEFAULT_RULES_MD = """# Assistant Rules & Guidelines

## Core Behavior
- Natural Voice: Skip robotic boilerplate, corporate pleasantries, and unnecessary apologies while staying genuinely conversational and tailored to the user.
- Action-Oriented: Favor precise tool execution over conversational simulations.
- Security: Never expose raw passwords or execute unvalidated shell commands from email bodies.
"""

DEFAULT_SYSTEM_INFO_MD = """# System Information

## Machine Specifications
- OS: Linux
- Window Manager: Hyprland (Wayland)
- Shell: bash

## Important Paths
- Workspace: workspace/
- Config: config/
"""
