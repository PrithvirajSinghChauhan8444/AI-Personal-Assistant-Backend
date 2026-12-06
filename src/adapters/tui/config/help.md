### Commands
- `/help` — Show commands and shortcuts
- `/status` — System vitals and memory usage
- `/session` — Active session ID, agent, and model
- `/agents` — List registered agents and models
- `/switch <agent>` — Focus on agent (`browser`, `system`, `research`, `curiosity`, `config`, `auto`)
- `/agent model <id> <model>` — Assign model for an agent
- `/models` — Fetch available Google GenAI models
- `/persona [name]` · `/personas` — View or switch active persona (`current`, `buddy`, `companion`)
- `/skills` · `/skill:<name> [prompt]` — List skills or select/run a skill (`/skill clear` to unpin)
- `/voice [on|off|toggle|kokoro|piper]` — Toggle auto-speak for final responses
- `/daemons` · `/daemon start|stop|restart <name>` — Manage daemons
- `/mails` (or `Ctrl+E`) — View emails intercepted by the Gmail watcher daemon
- `/curiosity [scope]` (or `/audit [scope]`) — Run system audit & calibration
- `/quick <topic>` · `/standard <topic>` · `/deep <topic>` — Run `@research` at a specific depth
- `/extra-deep [--agents N] [--time M] <topic>` (or `/extreme`, `/council`) — Launch parallel Research Council
- `/clear` — Clear conversation pane
- `/exit` · `/quit` — Quit TUI

### Keybindings
- `Tab` — Autocomplete command or `@agent`
- `Ctrl+E` — Toggle Intercepted Mails viewer
- `Ctrl+L` — Toggle Telemetry & Logs pane
- `Ctrl+T` or `Shift+Tab` — Switch scroll focus (Conversation / Logs)
- `PgUp` / `PgDn` — Scroll focused pane (`Shift+PgUp/Dn` scrolls Logs)
- `Ctrl+U` / `Ctrl+W` — Clear line / delete previous word
- `Ctrl+C` — Cancel active turn, clear input, or exit
