# Me2: Intelligent Personal Assistant

An autonomous desktop assistant that helps you organize files, manage communications, research the web, automate desktop workflows, and accomplish everyday computer tasks with complete user control and safety.

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.23%2B-00ADD8.svg?logo=go&logoColor=white)](https://golang.org)
[![Python Version](https://img.shields.io/badge/Python-3.10%2B-3776AB.svg?logo=python&logoColor=white)](https://www.python.org)
[![Platform](https://img.shields.io/badge/Platform-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)](ARCHITECTURE.md)

---

## Meet Me2: Your Autonomous Desktop Co-Pilot

Most modern AI assistants remain trapped inside browser tabs. They can draft an email or explain a code snippet, but they cannot see your local files, verify your schedule, organize your workspace, or assist with everyday computer workflows. Finishing even a simple project still forces you to constantly switch contexts between terminals, browser tabs, email inboxes, calendar views, and file managers.

**Me2 is an intelligent personal assistant engineered to live on your computer and work alongside you as a digital chief of staff.** 

Instead of requiring you to micromanage every individual action, Me2 translates high-level natural language goals into completed real-world actions. You state what you want to achieve, and Me2 coordinates a team of specialized helper agents to plan the steps, research the web, triage your inboxes, inspect your local code, and automate system tasks—always keeping you firmly in the driver's seat through a zero-trust human-in-the-loop safety model.

Me2 is model-agnostic, giving you the freedom to choose your cognitive engine: connect to frontier cloud models (Google Gemini, Anthropic Claude, OpenAI) or run 100% locally and privately on your own hardware via Ollama with zero telemetry.

---

## The Assistant Philosophy

### Breaking Out of the Chat Box
Traditional AI provides conversational advice; Me2 provides **collaborative execution**. It interfaces directly with your operating system, filesystem, git repositories, browser, and connected cloud services so you can move from brainstorming to execution without leaving your conversation.

### Autonomous Planning, Zero Micro-Management
When you hand Me2 a complex objective, you don't need to specify every micro-step. Its cognitive planner breaks your goal into an organized topological Directed Acyclic Graph (DAG), resolving prerequisites and executing independent subtasks concurrently.

### A Coordinated Team of Specialist Helpers
Rather than overloading a single prompt, Me2 operates like an executive office, delegating specialized parts of your plan to focused worker agents:
- **System Specialist (`@system`)**: Manages local files, processes, terminal utilities, document parsing, audio transcription, and desktop window management.
- **Web Researcher (`@research`)**: Gathers live information from the web, queries search engines, and synthesizes cited summaries.
- **Browser Automation Agent (`@browser`)**: Interacts directly with web interfaces, fills forms, clicks buttons, and collects web snapshots using Playwright.
- **Executive Secretary (`@productivity`)**: Triages Gmail inboxes, drafts replies, schedules Google Calendar events, tracks Google Tasks, and monitors Google Classroom coursework.
- **Memory Curator (`@memory`)**: Retains ongoing personal context, user rules, and past interactions across sessions using a 3-tier episodic memory vault.
- **Executive Summarizer (`@summarizer`)**: Synthesizes multi-worker findings into clear, structured final briefings.

### Supervised Partnership (Zero-Trust HITL)
Autonomy without oversight is dangerous. Me2 operates on a strict **Zero-Trust Safety Model**:
- **Read & Research (Instant)**: Looking up files, checking calendars, reading unread messages, or searching the web happens instantly (<5ms).
- **Destructive or External Actions (Supervised)**: Any action that alters your computer or communicates externally (deleting files, executing shell commands, killing processes, sending emails, committing code) pauses execution and prompts for your explicit, interactive confirmation (`[Y/n]`).

---

## How Your Assistant Works

```mermaid
flowchart LR
    Goal["🎯 Your Goal<br/>'Check unread project emails & draft a response'"] --> Plan["1. Cognitive Planner<br/>Decompose into structured task DAG"]
    Plan --> Helpers["2. Specialist Collaboration<br/>Query inbox, verify deadlines & recall preferences"]
    Helpers --> Draft["3. Prepare Staged Action<br/>Formulate draft reply"]
    Draft --> Gate{"4. Safety Gatekeeper (HITL)<br/>Approve action?"}
    Gate -->|Approved| Exec["5. Direct Desktop Execution<br/>Save draft & finalize"]
    Gate -->|Declined| Abort["Cancel action safely"]
    Exec --> Summary["6. Executive Briefing<br/>Structured final summary"]
```

### An Illustrative Turn

```text
> Check unread emails from the university, cross-reference deadlines with my syllabus, and draft a response

✦ [Me2 Planner] Decomposing objective into 3-stage plan:
  ├── Task 1: [@productivity] Fetch unread Gmail threads from domain "university.edu"
  ├── Task 2: [@research]     Verify assignment deadlines against course materials
  └── Task 3: [@productivity] Stage reply draft confirming submission schedule

✓ Task 1: Retrieved 2 unread emails from Prof. Miller (Subject: Final Project Submission)
✓ Task 2: Extracted deadline: Friday, 11:59 PM. Verified file format requirements.

════════════════════════════════════════════════════════════════════════════════
🛡️ [HUMAN-IN-THE-LOOP APPROVAL REQUIRED]
Worker '@productivity' requested action: gmail_send_draft
Recipient: miller@university.edu | Subject: Re: Final Project Submission
Action: Create new draft in Gmail
Approve draft creation? [Y/n]: Y
════════════════════════════════════════════════════════════════════════════════

✓ Draft created successfully in Gmail.

Summary:
• Retrieved 2 messages from Prof. Miller regarding your upcoming submission.
• Confirmed project deadline: Friday at 11:59 PM.
• Created a confirmation draft in your Gmail account ready for final review.
```

---

## Multiple Ways to Interact

Whether you prefer full immersion in your terminal, quick command-line scripts, or remote mobile access, Me2 adapts to your setup:

- **Bubble Tea Dual-Pane TUI**: A full-screen interactive terminal interface featuring streaming markdown, independent scrollback, and live agent status.
- **Streaming Terminal REPL**: A clean, conversational command-line loop with interactive approval prompts and progress spinners.
- **Single-Prompt Commands**: Non-interactive command execution ideal for shell scripts, cron jobs, and terminal pipes.
- **Telegram Bot Daemon**: Long-polling remote gateway enabling you to chat with your assistant, send file attachments, and approve actions from your phone.
- **Developer Workbench Web UI**: Built-in testbench at `http://localhost:8080` with real-time Server-Sent Events (SSE) telemetry and flight recording.

---

## System Architecture

Me2 uses a decoupled polyglot architecture separating high-speed system control from cognitive planning:

- **Control Plane (Go)**: Manages client interfaces (TUI, REPL, Telegram, Web), SQLite session persistence, the topological task scheduler, native OS tools, and safety policy enforcement.
- **Cognitive Plane (Python)**: Hosts the Layer 2 Manager Agent planner, specialist worker agents, and long-term memory retrieval.
- **Communication Bridge**: Fast, secure communication between Go and Python using kernel anonymous pipes and NDJSON RPC framing.

```
┌────────────────────────────────────────────────────────┐
│  Client Ingress (Bubble Tea TUI, CLI, Telegram, Web)   │
└───────────────────────────┬────────────────────────────┘
                            │
┌───────────────────────────▼────────────────────────────┐
│      Go Control Plane (Session Governor & Scheduler)   │
│  - SQLite Sessions         - Safety Gatekeeper (HITL)  │
│  - Native OS & MCP Tools   - Anonymous IPC Bridge      │
└───────────────────────────┬────────────────────────────┘
                            │  Kernel Pipes (NDJSON RPC)
┌───────────────────────────▼────────────────────────────┐
│    Python Cognitive Plane (Agent Swarm & Memory)       │
│  - Manager Agent (DAG)     - Specialist Worker Agents  │
│  - 3-Tier Memory Vault     - LLM Provider Adapters     │
└────────────────────────────────────────────────┘
```

For full architectural specifications, contracts, and layer details, see [ARCHITECTURE.md](ARCHITECTURE.md).

---

## Prerequisites

- **Go**: Version `1.23` or higher ([Download Go](https://golang.org/dl/))
- **Python**: Version `3.10` or higher ([Download Python](https://www.python.org/downloads/))
- **Git**: Installed and available on your system path
- **Node.js & npx** *(Optional)*: Required only when running external MCP servers
- **AI Model Credentials**: Google Gemini, Anthropic Claude, OpenAI, or a local [Ollama](https://ollama.ai) instance

---

## Installation

### 1. Clone the Repository

```bash
git clone https://github.com/PrithvirajSinghChauhan8444/AI-Personal-Assistant-Backend.git
cd AI-Personal-Assistant-Backend
```

### 2. Install Go Dependencies

```bash
go mod download
```

### 3. Set Up Python Virtual Environment

```bash
python3 -m venv .venv
source .venv/bin/activate  # On Windows: .venv\Scripts\activate
pip install -r requirements.txt
```

*(Optional)* Install browser binaries for web automation:

```bash
playwright install chromium
```

---

## Configuration

Copy the template configuration file:

```bash
cp config/.env.example config/.env
```

Open `config/.env` and configure your preferred model and credentials:

```ini
# Default Model Configuration
DEFAULT_MODEL=google:gemini-3.5-flash-lite
GEMINI_API_KEY=your_gemini_api_key_here

# Alternative Providers (Optional)
OPENAI_API_KEY=your_openai_key
ANTHROPIC_API_KEY=your_anthropic_key

# Offline Local Model via Ollama (Optional)
OLLAMA_HOST=http://localhost:11434
OLLAMA_MODEL=llama3.2

# Password required for authorizing high-risk tools
SYSTEM_PASSWORD=your_secure_password

# Telegram Gateway (Optional)
TELEGRAM_BOT_TOKEN=your_telegram_bot_token
TELEGRAM_ALLOWED_USERS=your_telegram_user_id
```

Additional configuration files:
- `config/safety_policies.json`: Risk levels and approval requirements.
- `config/agents.json`: Specialist worker agent manifests and model overrides.
- `config/mcp_servers.json`: External Model Context Protocol server registrations.

---

## Usage

### Interactive Bubble Tea TUI

Launch the full-screen interactive dual-pane terminal interface:

```bash
go run ./cmd/assistant --tui
```

### Standard Terminal REPL

Start the streaming conversational REPL:

```bash
go run ./cmd/assistant
```

### Single-Prompt Execution

Run a single instruction non-interactively and exit:

```bash
go run ./cmd/assistant --prompt "Summarize recent git changes and list open branches"
```

### Plan Preview (Dry-Run)

Decompose a goal into a topological task DAG without executing any tools:

```bash
go run ./cmd/assistant --plan-only --prompt "Review unread emails and stage calendar reminders"
```

### Telegram Gateway Daemon

Run the long-polling Telegram bot daemon for remote access:

```bash
go run ./cmd/telegram
```

### Developer Workbench

Start the embedded web testbench and telemetry dashboard:

```bash
go run ./cmd/bench-ui
```

Access the dashboard at `http://localhost:8080` to inspect live events, test approval flows, and review agent configurations.

### Command-Line Options

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--tui` | `false` | Launch full-screen interactive Bubble Tea dual-pane TUI |
| `--prompt <string>` | `""` | Execute a single instruction and exit |
| `--plan-only` | `false` | Run Manager Agent planner only and output the task DAG |
| `--telegram` | `false` | Start the Telegram Bot remote gateway daemon |
| `--watch-mail` | `true` | Enable background proactive Gmail watcher daemon |
| `--live-logs` | `false` | Stream live operational telemetry to the console |
| `--session <id>` | auto | Reconnect to an existing session ID in SQLite |
| `--standalone` | `false` | Run in standalone mode without Layer 4 Python bridge |
| `--workspace <dir>` | `workspace` | Working directory for session data and artifacts |

---

## Testing

Me2 includes test suites across Go and Python components:

```bash
# Run Go unit and tool tests
go test -v ./test/tools/... ./test/gateway/...

# Run Python worker agent tests
.venv/bin/pytest test/agents/ -v

# Run Native Go performance benchmarks
go run ./cmd/bench/tools
```

---

## Documentation

- [ARCHITECTURE.md](ARCHITECTURE.md): Comprehensive 7-layer design, IPC bridge contracts, and session lifecycle.
- [docs/MCP_AGENT_DEVELOPMENT_GUIDE.md](docs/MCP_AGENT_DEVELOPMENT_GUIDE.md): Authoring and integrating external MCP tools.
- [guide/BASE_AGENT_DEVELOPMENT_GUIDE.md](guide/BASE_AGENT_DEVELOPMENT_GUIDE.md): Specialist worker agent development and prompt design.
- [guide/TOOL_DEVELOPMENT_GUIDE.md](guide/TOOL_DEVELOPMENT_GUIDE.md): Adding native Go tools, input validation, and risk policies.
- [guide/adapters/OBSERVER_ADAPTER_GUIDE.md](guide/adapters/OBSERVER_ADAPTER_GUIDE.md): Building custom client adapters and observer sinks.
- [guide/README.md](guide/README.md): Index of core engine invariants and developer policies.

---

## Roadmap

### Current Capabilities

- Dual-engine polyglot architecture (Go Control Plane + Python Cognitive Plane)
- Layer 2 Manager Agent goal planning with topological DAG task scheduling
- Zero-trust Safety Gatekeeper with configurable HITL risk policies
- Native tool suite for filesystem, shell, process management, git, and Hyprland
- Full Google Workspace integration (Gmail, Calendar, Tasks, Classroom) with proactive mail watcher
- Local document parsing (PDF, DOCX, XLSX, TXT) and Whisper audio transcription
- Model Context Protocol (MCP) client hub integration
- 3-tier long-term memory vault with vector search and reflection
- Multi-channel interfaces: Bubble Tea TUI, terminal REPL, single-prompt CLI, and Telegram bot
- Embedded Developer Workbench with live SSE event streaming

### Planned Features

- Local neural voice synthesis (Kokoro ONNX & Piper TTS)
- Full interactive web client dashboard (REST / WebSocket / SSE)
- Mobile companion app for notifications and remote approvals

---

## Contributing

Contributions are welcome. To get started:

1. Fork the repository and create a feature branch (`git checkout -b feature/your-feature`).
2. Ensure code follows conventions:
   - Go: Format using `gofmt` and maintain idiomatic error handling.
   - Python: Follow PEP 8 and include type annotations.
3. Add tests in `test/` for new functionality.
4. Verify that all tests pass (`go test ./...` and `pytest test/`).
5. Open a pull request with a clear description of your changes.

---

## License

This project is licensed under the [MIT License](LICENSE).

---

## Acknowledgments

- [Charmbracelet](https://charm.sh) for Bubble Tea and Lip Gloss.
- [Playwright](https://playwright.dev) for browser automation.
- [Ollama](https://ollama.ai) for local model execution.
- The Model Context Protocol (MCP) community for open agent tool standards.
