import type { McpPlugin, SpeechSettings } from '../types/memory';

export const INITIAL_MCP_PLUGINS: McpPlugin[] = [
  {
    id: 'youtube',
    name: 'YouTube Transcripts & Search',
    description:
      'Pull full video transcripts, timestamps, and summaries from any YouTube link without watching the whole video.',
    category: 'Media & Web',
    enabled: true,
    runtimeLabel: 'Local Python MCP',
    samplePrompt: 'Summarize the key takeaways from this YouTube tutorial link with timestamps.',
  },
  {
    id: 'excalidraw',
    name: 'Excalidraw Visual Diagrams',
    description:
      'Create clean flowcharts, study mind-maps, and visual plans saved straight to your Artifacts folder.',
    category: 'Visual & Docs',
    enabled: true,
    runtimeLabel: 'Local Python MCP',
    samplePrompt: 'Draw a simple Excalidraw flowchart for my weekly study & bill schedule.',
  },
  {
    id: 'playwright',
    name: 'Playwright Browser Automation',
    description:
      'Visit web portals, check order statuses, take screenshots, and stage form entries for your approval.',
    category: 'Media & Web',
    enabled: true,
    runtimeLabel: 'Headless Chromium',
    samplePrompt: 'Open my university portal screenshot and check if grades posted.',
  },
  {
    id: 'fetch',
    name: 'Web Page Reader (Fetch)',
    description:
      'Cleanly read long articles, recipes, or documentation pages into ad-free text.',
    category: 'Media & Web',
    enabled: false,
    runtimeLabel: 'uvx mcp-server-fetch',
    samplePrompt: 'Fetch this article URL and give me a 5-bullet summary.',
  },
  {
    id: 'tmux',
    name: 'Terminal Session Manager (tmux)',
    description:
      'Runs background desktop tasks cleanly when you need long-running commands supervised.',
    category: 'Developer & OS',
    enabled: true,
    runtimeLabel: 'npx tmux-mcp',
    samplePrompt: 'Check if any background tasks are currently running.',
  },
  {
    id: 'github',
    name: 'GitHub Workspace Connector',
    description:
      'Check repository issues, pull requests, and project updates when needed.',
    category: 'Developer & OS',
    enabled: false,
    runtimeLabel: 'Optional Token',
    samplePrompt: 'List open pull requests assigned to me.',
  },
];

export const INITIAL_SPEECH_SETTINGS: SpeechSettings = {
  enabled: true,
  engine: 'kokoro',
  voice: 'am_michael (Natural English)',
  speed: 1.0,
};
