# Telegram Bot Ingress & Observer Adapter

The `telegram` package provides a production-grade Telegram Bot integration for the AI Personal Assistant backend. It functions both as an **Execution Observer** (streaming live progress and telemetry) and as a **Bidirectional Ingress Gateway Daemon** (long-polling, user authorization, interactive commands, and Human-in-the-Loop clearances).

---

## Architecture & Responsibilities (Clean Code / SRP)

```
                       ┌────────────────────────────────────────┐
                       │ Telegram API (api.telegram.org)       │
                       └───────────────────▲────────────────────┘
                                           │ Long-polling / HTTP
                       ┌───────────────────▼────────────────────┐
                       │  BotService (service.go)               │
                       │  - Long-polling daemon                 │
                       │  - Security user whitelist             │
                       │  - Interactive commands & callbacks    │
                       └───────────┬────────────────┬───────────┘
                                   │                │
            ┌──────────────────────▼───────┐   ┌────▼────────────────────────┐
            │ SessionManager (session.go)  │   │ TurnRunner (turn_runner.go) │
            │ - chat_id -> session_id      │   │ - Typing heartbeat          │
            │ - pending HITL store         │   │ - Progress updater (1s edit)│
            │ - Whitelist authorization    │   │ - Answer chunking           │
            └──────────────────────────────┘   └─────────────┬───────────────┘
                                                             │
                                               ┌─────────────▼───────────────┐
                                               │ Layer 1 Gateway             │
                                               │ (SubmitTurn / RespondHITL)  │
                                               └─────────────────────────────┘
```

### Module Breakdown
* **`types.go`**: Domain models for Telegram Bot API (`Update`, `Message`, `User`, `Chat`, `CallbackQuery`, `InlineKeyboardMarkup`, `Config`).
* **`client.go`**: `BotClient` interface, official `HTTPBotClient` implementation, and `MockBotClient` test double.
* **`formatter.go`**: Message splitting under character limits (preserving ```` ``` ```` code fences), status rendering, HITL approval prompt building, and metrics formatting.
* **`session.go`**: `SessionManager` managing per-chat sessions, HITL pending states, and authorization whitelisting.
* **`turn_runner.go`**: Manages execution turn lifecycle, typing heartbeat actions, throttled progress updates, and answer delivery.
* **`auth.go`**: Session-scoped Google Workspace OAuth delivery handler, transmitting live login links and inline buttons directly to Telegram.
* **`service.go`**: Long-polling background daemon routing inbound updates, interactive commands, and callback queries.
* **`adapter.go`**: Observer implementation implementing `gateway.ExecutionObserver`.
* **`env.go`**: Environment and `.env` configuration loader.

---

## Configuration

Set the following in `.env` or your process environment:

| Variable | Description | Example |
| :--- | :--- | :--- |
| `TELEGRAM_BOT_TOKEN` | Bot API token obtained from @BotFather | `8897267617:AAGbisy...` |
| `TELEGRAM_ALLOWED_USER_IDS` | Comma-separated list of numeric Telegram User IDs | `1909188006, 12345678` |
| `TELEGRAM_API_URL` | Optional custom Telegram Bot API endpoint (e.g. for local Bot API servers supporting 2GB uploads) | `http://localhost:8081` (default: `https://api.telegram.org`) |
| `TELEGRAM_THROTTLE_MS` | Throttle interval between status message edits (ms) | `1000` |
| `TELEGRAM_POLLING_TIMEOUT_SEC` | Long-polling HTTP timeout (seconds) | `30` |

---

## Running the Telegram Adapter

### Via Assistant CLI:
```bash
go run cmd/assistant/main.go --telegram
```

### Via Dedicated Telegram Daemon:
```bash
go run cmd/telegram/main.go
```

---

## Commands & Interaction

* **Any text**: Submits an interactive turn to the assistant with live status progress and typing feedback. If you ask to send or share single files, multiple specific files, or entire directories (e.g., *"Send me the reports folder"* or *"Send invoice.pdf and notes.txt"*), the assistant locates/packages them and confirms Telegram delivery.
* **/getfile `[--files] <path...>`** (or **/sendfile**): Dispatches single files, multiple specific files, glob patterns, or entire directories from your host machine directly to this Telegram chat with zero LLM inference overhead and delivery confirmation. Directories are packaged as `.zip` archives by default (pass `--files` to send files individually). Supports home paths (`~/Documents/...`), quoted paths with spaces, relative paths, and absolute paths.
* **/start**: Displays welcome message and available commands.
* **/login `[account]`** (or **/auth**): Initiates Google Workspace OAuth flow and delivers the authorization login link with an interactive one-click button directly to this Telegram chat.
* **/help**: Shows operational guidance.
* **/reset** or **/clear**: Clears current conversation context and creates a fresh session.
* **/status**: Queries live phase, active agent, and subtask status from Gateway.
* **/restart** or **/reload**: Rebuilds the binary, reloads configuration and agents, and restarts the server in-place.
  * `/restart`: Pre-flight validates configs and Python, recompiles Go binary, and replaces server process.
  * `/restart quick` (or `no-build`): Skips Go compilation and reloads server immediately (for Python/prompt/config changes).
  * `/restart rebuild`: Explicitly triggers full recompilation and in-place restart.
  * `/restart help`: Shows syntax and restart options.
* **/approve `[feedback]`**: Authorizes a paused HITL action.
* **/deny `[feedback]`**: Rejects a paused HITL action.
* **Inline Buttons**: Directly click `[✅ Approve]` or `[❌ Deny]` buttons on approval prompts.

---

## Remote Hot Restart & Pre-Flight Validation

The `/restart` command is designed for remote server operation via Telegram:
1. **Zero-Trust Security**: Only authorized user IDs in `TELEGRAM_ALLOWED_USER_IDS` can trigger a restart.
2. **Pre-Flight Validation**:
   - Validates all JSON configs in `config/` (`system.json`, `agents.json`, `safety_policies.json`, `tools.json`).
   - Validates Python syntax in `src/` via `compileall`.
   - Recompiles the Go binary via `go build`.
   - If any validation or build error occurs, the restart is aborted, the exact error is rendered in Telegram, and the existing server remains running safely without crashing.
3. **Graceful Teardown & Seamless Re-Exec**:
   - Drains pending Telegram long-poll requests and shuts down the poller.
   - Gracefully terminates the Python bridge daemon, stops watchers, and checkpoints the SQLite database.
   - Executes `syscall.Exec` in-place, preserving PID, background terminal, and systemd attachments.
4. **Startup Handshake & Feedback**:
   - On reboot, the newly started server detects the pending restart request and sends/edits a confirmation message to the Telegram user with the reboot duration and system status.
