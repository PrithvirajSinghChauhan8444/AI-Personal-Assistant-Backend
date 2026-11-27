import type {
  CuriosityQuestion,
  MemoryEntry,
  VaultDocument,
} from '../types/memory';

export const INITIAL_MEMORIES: MemoryEntry[] = [
  {
    id: 'mem-1',
    tier: 'preference',
    title: 'Prefer morning focus blocks before 11:30 AM',
    detail: 'Avoid scheduling non-urgent calls before 11:30 AM unless marked high priority.',
    source: 'Told Me2 directly',
    updatedAt: '3 days ago',
  },
  {
    id: 'mem-2',
    tier: 'preference',
    title: 'Ask before sending any external email or deleting files',
    detail: 'Always prepare Gmail drafts or file move previews for 1-click confirmation.',
    source: 'Safety default',
    updatedAt: 'Active rule',
  },
  {
    id: 'mem-3',
    tier: 'account',
    title: 'Personal vs. University Gmail routing',
    detail: 'Use University Gmail for professors and coursework; use Personal Gmail for bills, receipts, and travel.',
    source: 'Account setup',
    updatedAt: 'Last week',
  },
  {
    id: 'mem-4',
    tier: 'account',
    title: 'Default receipts folder: ~/Documents/Receipts/2026',
    detail: 'Monthly utility bills and PDF invoices are archived by year and month.',
    source: 'Learned from Downloads cleanup',
    updatedAt: '2 days ago',
  },
  {
    id: 'mem-5',
    tier: 'fact',
    title: 'Laptop extended warranty expires March 18, 2027',
    detail: 'Extracted from warranty_certificate.pdf including battery coverage.',
    source: 'Document scan',
    updatedAt: '2 days ago',
  },
  {
    id: 'mem-6',
    tier: 'fact',
    title: 'Prefers window seats & quiet rooms when traveling',
    detail: 'Applied automatically during weekend trip comparisons.',
    source: 'Travel session',
    updatedAt: '5 hours ago',
  },
];

export const INITIAL_VAULT_DOCS: VaultDocument[] = [
  {
    id: 'vault-profile',
    filename: 'profile.md',
    title: 'Personal Profile & Contacts',
    description: 'Your name, timezone, daily schedule preferences, and connected account aliases.',
    updatedAt: 'Updated 2 days ago',
    content: `# Profile\n- Name: Alex Rivera\n- Timezone: Asia/Kolkata\n- Focus hours: 09:00 AM – 11:30 AM daily\n\n## Accounts\n- Personal Gmail: alex.rivera@gmail.com (bills, travel, receipts)\n- University Gmail: arivera@university.edu (professors, Google Classroom)`,
  },
  {
    id: 'vault-rules',
    filename: 'rules.md',
    title: 'Assistant Boundaries & Rules',
    description: 'Standing habits and zero-trust rules Me2 always follows.',
    updatedAt: 'Updated last week',
    content: `# Standing Rules\n1. Never send an email automatically—always save a draft and ask first.\n2. Never delete files in Downloads without showing a preview.\n3. Keep summaries concise with bullet points and exact due dates.`,
  },
  {
    id: 'vault-workflows',
    filename: 'workflows.md',
    title: 'Everyday Workflows',
    description: 'How you like receipts filed, emails triaged, and routines run.',
    updatedAt: 'Updated 3 days ago',
    content: `# Workflows\n- Receipts & Utility Bills -> ~/Documents/Receipts/2026\n- Study Reading PDFs -> ~/Documents/Reading\n- Morning Brief -> Unread urgent mail + today calendar + Classroom deadlines`,
  },
  {
    id: 'vault-devices',
    filename: 'devices.md',
    title: 'Devices & Desktop Setup',
    description: 'Hardware, display, and desktop environment discovered read-only by Curiosity.',
    updatedAt: 'Synced today',
    content: `# System & Devices\n- OS: Linux Desktop (Hyprland / Wayland)\n- Terminal: Kitty + tmux\n- Local AI: Ollama ready for private offline mode\n- Mobile Companion: Telegram Bot (@me2_companion_bot)`,
  },
];

export const INITIAL_CURIOSITY_QUESTIONS: CuriosityQuestion[] = [
  {
    id: 'cur-1',
    question: 'Where should Me2 save downloaded university lecture slides by default?',
    context: 'Noticed several PDFs in ~/Downloads from CS 402 and HUM 210.',
    suggestions: [
      '~/Documents/University/Lectures',
      '~/Documents/Reading',
      'Ask me each time',
    ],
  },
  {
    id: 'cur-2',
    question: 'When would you like your daily Morning Brief summary delivered?',
    context: 'Proactive Gmail Watcher is enabled for your primary inbox.',
    suggestions: [
      '8:30 AM on weekdays',
      '9:00 AM every day',
      'Only when I open Me2',
    ],
  },
];
