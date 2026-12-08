# AGENTS.md — AI Personal Assistant Backend

Guidance for coding agents working in this repository.

## 1. Architecture Overview

This is a **polyglot 7-layer personal assistant backend** (Go control plane + async Python cognitive plane):
- **Layer 1 — Adapters & Gateway (Go):** `src/adapters/{cli,tui,telegram,web}/`, `src/gateway/`
- **Layer 2 — Orchestrator & Manager Agent (Go + Python):** `src/orchestrator/`, `src/orchestrator/manager/` (sole cognitive planner; has **zero** leaf tools)
- **Layer 3 — Native Tool Engine (Go):** `src/tools/{fs,git,hyprland,net,sys,browser}/`
- **Layer 4 — Anonymous Stdio Bridge:** NDJSON over stdin/stdout between Go and Python
- **Layer 5 — Memory Layer (Python):** `src/memory/`
- **Layer 6 — Specialist Worker Agents (Python):** `src/agents/{system,browser,research,productivity,memory,curiosity,config,summarizer}/`, unified by `src/agents/engine/react_engine.py` (`run_worker_agent`)
- **Layer 7 — Model Engine (Python + Go):** `src/models/`

See `ARCHITECTURE.md` and `PRODUCT.md` for full specifications.

## 2. Key Directories

- `cmd/assistant/` — Main Go binary entrypoint
- `src/skills/` — Cross-platform `SKILL.md` subsystem:
  - Go shared module (`package skills`): `skill_registry.go`, `skill_registry_test.go` (reusable across `tui`, `cli`, `telegram`, `web`)
  - Python plane: `skill_models.py`, `skill_loader.py`, `skill_tools.py`, `__init__.py`
- `config/` — Runtime JSON configs (`agents.json`, `system.json`, `skills.json`, `safety_policies.json`, `mcp_servers.json`)
- `frontend/` — React + TypeScript + Vite web UI
- `tests/` — Python `pytest` suite (`pytest.ini` configures `pythonpath = .`)

## 3. Build, Test & Verification Commands

- **Go unit tests (all or targeted):**
  ```bash
  go test ./src/skills/... ./src/adapters/tui/... -v
  go test ./src/...
  ```
- **Go binary build check:**
  ```bash
  go build -o /dev/null ./cmd/assistant
  ```
- **Python tests (always use `.venv`):**
  ```bash
  ./.venv/bin/pytest tests/test_skills.py tests/test_react_engine.py tests/test_environment_context.py -v
  ./.venv/bin/pytest
  ```
- **Frontend:**
  ```bash
  cd frontend && npm run build
  ```

## 4. Architectural Invariants & Conventions

- **Manager vs. Workers:** Never add leaf tools to `ManagerAgent` (`src/orchestrator/manager/`), and never place `ManagerAgent` inside `src/agents/`. All specialist workers execute through `run_worker_agent()` in `src/agents/engine/react_engine.py`.
- **Strict Unidirectional Layer Boundaries:** Lower layers must never import higher layers (e.g., Layer 7 `src/models/` and Layer 5 `src/memory/` must never import Layer 6 `src/agents/` or Layer 2 `src/orchestrator/`; Layer 2 `src/orchestrator/` must never import Layer 1 `src/gateway/`). Place shared boundary contracts and config loaders in neutral packages rather than inside a specific layer.
- **No Layer Bypasses (Dependency Inversion):** Layer 1 adapters (`tui`, `cli`, `telegram`, `web`) and `gateway` must not import Layer 3 concrete tool packages (`src/tools/*`) or Layer 2 internal stores (`src/orchestrator/session`) directly. Depend on narrow interfaces defined by the consumer and wired at the composition root (`src/bootstrap/`).
- **No Language Mixing or Script Leakage in `src/`:** Do not place Go source files inside Python worker/model directories (e.g., `src/agents/`, `src/models/`), and do not place benchmark/CLI scripts inside production `src/` packages (put them in `cmd/`, `scripts/`, or `tests/`).
- **No Global Mutable State or `sys.path` Hacks:** Encapsulate runtime state, observers, and registries in injected instances rather than module-level mutable globals. Never mutate `sys.path` in library modules.
- **Shared Cross-Adapter Logic in Go:** Reusable domain logic (like `assistant/src/skills`) belongs in a shared `src/<domain>/` package—never inside a single adapter (`src/adapters/tui/`, `cli/`, `telegram/`, `web/`).
- **Sub-Modules Over Monoliths:** Keep source files focused on one cohesive responsibility (target ≤350 lines; split before exceeding ~500 lines). When a file accumulates distinct concerns (e.g., input parsing vs. slash commands vs. rendering; scanning vs. formatting vs. LLM calls; OAuth client vs. token store), split them into focused sub-modules inside a sub-package and import them into the main module.
- **No Host/User Path Leaks:** Never hardcode local usernames, `/home/<user>/...` paths, or machine-specific roots in configs, prompts, or code. Use `{workspace_dir}`, relative paths, or `~` resolved at runtime.
- **Explicit Error Handling:** Do not swallow errors with empty `except Exception: pass` or silent `if err != nil { return }`. Return wrapped errors in Go and log/propagate specific exceptions in Python.
- **Safety & Secrets:** Never commit `config/.env`, `config/token*.json`, `config/credentials.json`, `not_comit/`, or `reference/`. Leave `not_comit/` (except `not_comit/changelog/` for mandatory task changelogs) and `reference/` untouched unless explicitly asked, and never leave stray `workspace/` or `.log` artifacts inside `src/`.

## 5. Naming & Code Writing Standards

### Naming Conventions
- **Folders / Packages:**
  - Go packages: short, lowercase domain nouns (`skills`, `gateway`, `planner`, `tui`, `fs`, `sys`).
  - Python packages: strictly lowercase `snake_case` (`src/skills/`, `src/agents/engine/`, `src/orchestrator/manager/`). Never use `PascalCase` directory or module names (e.g., `Base/`, `AgentTools/`, `AgentHooks.py`).
- **Files:**
  - Use complete, domain-qualified names (`skill_registry.go`, `skill_loader.py`, `skill_models.py`, `skill_tools.py`, `turn_runner.go`). Avoid bare generic names (`registry.go`, `utils.py`, `helpers.go`, `common.py`, `all.go`, `modes.py`).
  - Place files in the domain package that matches their responsibility (e.g., audio/media tools belong in `src/tools/audio/` or `src/tools/media/`, not `src/tools/fs/`).
  - Never create a `<name>.py` file alongside a `<name>/` package directory (causes Python import shadowing), and remove unused backward-compatibility wrapper shims instead of keeping dead re-exports.
  - Tests: `<file>_test.go` (Go, beside the source) and `tests/test_<module>.py` (Python).
- **Classes, Structs & Interfaces:**
  - `PascalCase` nouns describing the entity or responsibility (`SkillLoader`, `Registry`, `AgentTurnResult`, `ToolDispatcher`). Avoid vague names (`Manager`, `Data`, `Info`, `Helper`, `Obj`).
- **Functions & Methods:**
  - Verb-first, intention-revealing names for actions (`Discover`, `ParseCommand`, `FormatDirective`, `run_worker_agent`, `build_skill_index_prompt`); predicate/noun names for queries (`Find`, `IsVoiceEnabled`, `matches_worker`).
  - Go: `PascalCase` (exported) / `camelCase` (unexported). Python: `snake_case` (`_leading_underscore` for internal helpers).
  - Avoid unqualified `handle_*`, `process_*`, or `do_*`.
- **Variables & Constants:**
  - `camelCase` in Go (`skillName`, `wsDir`), `snake_case` in Python (`workspace_dir`, `preloaded_names`). Never use `data`, `result`, `item`, `temp`, `val`, or `obj` when a domain name fits.
  - Constants: `PascalCase` typed constants in Go (`ActionList`, `RoleSystem`); `UPPER_SNAKE_CASE` in Python (`SKILL_TOOLS`, `CLAUDE_TOOL_SHIM`).

### How to Write Code
- **Small & Single-Purpose:** Target ≤20–30 lines per function, one level of abstraction, cyclomatic complexity ≤10, nesting depth ≤5 (use early returns), and parameters ≤4 (introduce a config struct/dataclass above 4; avoid boolean flag arguments). Extract helpers instead of writing multi-phase functions with step-number comments (`# 1. ...`, `# 2. ...`).
- **No Duplication:** Keep one canonical owner for shared logic (e.g., auth, token stores, markdown/config parsers) rather than duplicating implementations across files or across Go and Python.
- **Explicit Errors:** Return wrapped errors in Go (`fmt.Errorf("...: %w", err)`); catch specific exceptions and log or propagate in Python—never silently swallow failures.
- **No Speculation (YAGNI):** Do not add unused config flags, interfaces, or wrappers without an active caller.
- **Comments:** Explain *why* (invariants, constraints, edge cases), never *what* the code does. Delete commented-out code and step-number scaffolding. Keep docstrings concise on public APIs.

## 6. Mandatory Task Changelog (`not_comit/changelog/`)

- **Always Log Completed Work:** At the end of every task or feature an agent works on, it MUST create a markdown changelog file inside `not_comit/changelog/` (create the directory if it does not exist).
- **Filename Format:** Include the date, time, and feature worked on:
  `not_comit/changelog/YYYY-MM-DD_HH-MM_<feature-slug>.md` (e.g., `2026-12-08_14-54_agent-changelog-rule.md`).
- **Required Contents:** Every changelog file MUST include:
  1. **User Request (Verbatim):** The exact prompt/instructions the user gave, preserved as-is without paraphrasing.
  2. **What Was Done:** Summary of all changes made, including affected file paths and behaviors added/updated/removed.
  3. **How It Was Done:** Technical approach, key design decisions, and verification/test commands executed with their outcomes.
