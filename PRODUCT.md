# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

React + Vite + TypeScript + Tailwind CSS in a standalone `frontend/` directory (frontend-only wireframe first; backend API integration deferred to a later phase).

## Users

Everyday computer users who want a smart, approachable personal co-pilot for daily tasks—not a developer-only coding CLI and not an enterprise business management suite. The user speaks naturally (or clicks one-click quick actions) to offload daily digital chores across their inbox, schedule, files, browser, and local system while staying firmly in control.

## Product Purpose

Me2 turns plain-language daily requests into coordinated real-world actions on the user's computer and connected services. Success means anyone can sit down, click or ask for what they need in seconds, watch the assistant plan and coordinate its specialist helpers transparently, and approve sensitive steps with a single clear decision—without touching a terminal or juggling five apps.

## Positioning

Unlike developer-focused coding agents or corporate workflow bots, Me2 is an active, everyday personal chief of staff that lives alongside the user's OS, local files, browser, and personal accounts (Gmail, Calendar, Tasks, Classroom), pairing proactive memory and background awareness with a zero-trust Human-in-the-Loop (HITL) approval model.

## Operating Context

- **Multi-surface ecosystem:** Me2 already has a decoupled Go Control Plane + Python Cognitive Plane backend (`src/`), Bubble Tea TUI, terminal REPL, Telegram daemon, and a developer workbench. The new `frontend/` web interface is the primary human-facing daily workspace.
- **Core workflow loop:** User states a goal or triggers a one-click starter -> Cognitive Planner builds a multi-step task plan -> Specialist Helpers (`@productivity`, `@research`, `@browser`, `@system`, `@memory`, `@curiosity`, `@summarizer`) collaborate -> High-risk/external actions pause for clear one-click HITL approval -> Final structured briefing and persistent session history.
- **Standalone wireframe phase:** The initial web UI runs entirely with rich, realistic mocked/local interactive state so layout, flows, and modularity can be iterated before connecting to `src/adapters/web` (`/api/turn`, `/api/hitl`, `/api/snapshot`, `/api/stream`, `/ws`).

## Capabilities and Constraints

- **Confirmed capabilities from repo:** Specialist workers (`productivity`, `research`, `browser`, `system`, `memory`, `curiosity`, `summarizer`), Layer 2 DAG planner, Zero-Trust HITL safety gatekeeper (`config/safety_policies.json`), multi-provider LLM engine (Gemini, Claude, OpenAI, local Ollama), proactive Gmail watcher, document parsing (PDF/DOCX/XLSX), audio transcription, and MCP server integrations.
- **Required web views & states:**
  - Main workspace stage (welcome starter state + active multi-turn conversation with live plan steps and HITL approval cards).
  - Chat history panel supporting both compact rail and expanded drawer/full view with search, selection, session previews, and new-chat creation.
  - Specialist helpers / AI tools views, Memory Vault & Preferences, Activity/Notifications feed, and a comprehensive Configuration & Safety Policies page (models, agents, connected accounts, HITL risk rules).
- **Architectural constraints:** Must live in a completely separate `frontend/` folder, strictly modular (small single-purpose components, feature-grouped folders, clean TypeScript types, readable code), with zero backend dependency during this phase.

## Brand Commitments

- **Product name:** Me2 (Intelligent Personal Assistant).
- **Layout inspiration (binding reference):** `not_comit/Design/interface.jpeg` — three-column luminous workspace shell (left navigation & tools rail with user card at bottom, centered welcoming stage with emblem + greeting + 3 quick-action cards + pinned bottom prompt composer, and right-hand collapsible/expandable Chat History panel with search, rich session previews, and primary "Create new chat" action).

## Evidence on Hand

- `README.md` & `ARCHITECTURE.md`: Verified 7-layer Go + Python architecture, specialist worker roster, HITL approval model, and multi-provider LLM support.
- `config/agents.json` & `config/safety_policies.json`: Verified active agents (`manager`, `browser`, `curiosity`, `memory`, `productivity`, `research`, `summarizer`, `system`) and tool risk classifications.
- `not_comit/Design/interface.jpeg`: Visual layout reference for the 3-column workspace shell.
- **Absences (must not fabricate as live data):** No live backend connection in this phase; all sessions, messages, agent runs, notifications, memory items, and configurations must be clearly structured as interactive local/mock workspace state ready for future API binding.

## Product Principles

1. **One-click simplicity over technical jargon:** Everyday people should trigger complex multi-step chores as easily as clicking a starter card or typing a casual sentence.
2. **Transparent agency with zero-trust safety:** Always show what Me2 plans to do and pause clearly for human approval before sending emails, altering files, or running external actions.
3. **Calm, modular clarity:** Keep each surface focused on the current task—progressive disclosure for plan details and settings, never overwhelming the daily workspace with telemetry noise.
4. **Active everyday helpfulness:** Surface timely context (inbox highlights, upcoming deadlines, learned preferences) proactively rather than waiting like a passive chat box.
