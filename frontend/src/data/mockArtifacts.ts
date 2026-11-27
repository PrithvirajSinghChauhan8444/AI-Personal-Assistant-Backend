import type { ArtifactItem } from '../types/memory';

export const INITIAL_ARTIFACTS: ArtifactItem[] = [
  {
    id: 'art-1',
    title: 'Weekend Trip & Stay Comparison',
    filename: 'weekend_trip_summary.md',
    kind: 'report',
    sizeLabel: '42 KB',
    createdAt: '5h ago',
    summary:
      'Side-by-side comparison of 3 Saturday morning express trains and refundable boutique stays near Central Station.',
    sourceHelper: 'research',
    sharedToTelegram: true,
  },
  {
    id: 'art-2',
    title: 'Monthly Budget & Utility Flow',
    filename: 'monthly_budget_flow.excalidraw',
    kind: 'diagram',
    sizeLabel: '18 KB',
    createdAt: 'Yesterday',
    summary:
      'Visual Excalidraw diagram mapping recurring bills, savings buckets, and monthly due dates.',
    sourceHelper: 'summarizer',
    sharedToTelegram: false,
  },
  {
    id: 'art-3',
    title: 'Electric Bill & Invoice Extract',
    filename: 'november_utility_parsed.pdf',
    kind: 'document',
    sizeLabel: '148 KB',
    createdAt: 'Yesterday',
    summary:
      'Parsed PDF statement showing $64.20 balance due Dec 3, account reference, and payment portal link.',
    sourceHelper: 'system',
    sharedToTelegram: false,
  },
  {
    id: 'art-4',
    title: 'Team Sync Voice Memo Transcript',
    filename: 'demo_sync_notes_whisper.txt',
    kind: 'transcript',
    sizeLabel: '24 KB',
    createdAt: '2 days ago',
    summary:
      'Transcribed 12-minute audio memo with 4 key action items and owner assignments extracted.',
    sourceHelper: 'system',
    sharedToTelegram: true,
  },
];
