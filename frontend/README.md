# Me2 Frontend Workspace

Standalone, modular React + Vite + TypeScript + Tailwind CSS web interface for **Me2: Intelligent Personal Assistant**.

This initial wireframe runs entirely on local interactive state (no backend connection required yet) so layout, flows, and component boundaries can be refined before wiring into `src/adapters/web`.

## Folder Structure

```text
frontend/
├── public/fonts/           # Self-hosted Figtree & JetBrains Mono variable fonts
└── src/
    ├── types/              # Domain TypeScript contracts (chat, agent, config, memory, navigation)
    ├── data/               # Mock sessions, routines, helpers, memories, notifications, config & responder
    ├── state/              # WorkspaceContext (centralized client state & actions)
    ├── styles/             # Tailwind v4 tokens, font declarations & scrollbar/focus utilities
    ├── components/
    │   ├── ui/             # Reusable atomic primitives (Emblem, Button, Card, Badge, Switch, SearchInput, HelperAvatar)
    │   └── layout/         # 3-column AppShell, SidebarNav, RightHistoryRail, MobileHeader
    └── features/
        ├── workspace/      # WelcomeStage, StarterCard, ConversationThread, PlanStepList, ApprovalCard, CommandComposer
        ├── history/        # Compact & Expanded Chat History views, search, bulk actions, CreateChatButton
        ├── daily/          # Daily Hub & one-click everyday routines
        ├── approvals/      # Zero-Trust HITL approval queue & proactive alerts
        ├── helpers/        # Specialist Helpers directory & sample launchers
        ├── memory/         # 3-tier Memory Vault (Preferences, Accounts, Facts)
        └── config/         # General, AI Models, Safety & HITL Policies, Connected Accounts
```

## Run Locally

```bash
cd frontend
npm install
npm run dev
```
