import type { HelperId } from '../types/agent';
import type { ChatMessage } from '../types/chat';

export function buildSimulatedAssistantTurn(
  prompt: string,
  selectedHelper: HelperId,
  sessionId: string
): ChatMessage {
  const lower = prompt.toLowerCase();
  const idBase = `msg-${Date.now()}`;

  if (lower.includes('email') || lower.includes('inbox') || lower.includes('calendar') || selectedHelper === 'productivity') {
    return {
      id: `${idBase}-a`,
      role: 'assistant',
      helper: 'productivity',
      timestamp: 'Just now',
      content:
        'I scanned your unread messages and checked your calendar for conflicts. Two items need a quick look: an electricity bill due Dec 3 and an invitation for Thursday afternoon. Would you like me to save the calendar reminder?',
      planSteps: [
        {
          id: `${idBase}-s1`,
          label: 'Checked Personal & University Gmail unread threads',
          helper: 'productivity',
          status: 'done',
        },
        {
          id: `${idBase}-s2`,
          label: 'Verified Thursday & Friday availability in Google Calendar',
          helper: 'productivity',
          status: 'done',
        },
        {
          id: `${idBase}-s3`,
          label: 'Stage calendar reminder for Electricity Bill ($64.20)',
          helper: 'productivity',
          status: 'waiting_approval',
        },
      ],
      approval: {
        id: `apr-${Date.now()}`,
        sessionId,
        actionTitle: 'Add calendar reminder: Pay Electricity Bill',
        toolName: 'calendar_create_event',
        helper: 'productivity',
        risk: 'LOW',
        summary: 'Add a 15-minute reminder on Dec 2 at 10:00 AM so you do not miss the Dec 3 due date.',
        details: [
          { label: 'Calendar', value: 'Primary Schedule' },
          { label: 'When', value: 'Dec 2, 10:00 AM – 10:15 AM' },
          { label: 'Note', value: '$64.20 statement from Personal Gmail' },
        ],
        status: 'pending',
        createdAt: 'Just now',
      },
      followUpSuggestions: ['Draft a reply to the latest invite', 'Check tasks due this week'],
    };
  }

  if (lower.includes('download') || lower.includes('file') || lower.includes('pdf') || lower.includes('folder') || selectedHelper === 'system') {
    return {
      id: `${idBase}-a`,
      role: 'assistant',
      helper: 'system',
      timestamp: 'Just now',
      content:
        'I inspected your local workspace folders without modifying any files yet. I found 9 recent PDFs and screenshots that can be neatly sorted into Documents. Confirm below if you want me to move them.',
      planSteps: [
        {
          id: `${idBase}-s1`,
          label: 'Scanned ~/Downloads for recent documents and images',
          helper: 'system',
          status: 'done',
        },
        {
          id: `${idBase}-s2`,
          label: 'Prepared safe folder grouping (0 deletions)',
          helper: 'system',
          status: 'waiting_approval',
        },
      ],
      approval: {
        id: `apr-${Date.now()}`,
        sessionId,
        actionTitle: 'Move 9 sorted files into ~/Documents',
        toolName: 'fs_organize_batch',
        helper: 'system',
        risk: 'MEDIUM',
        summary: 'Moves 5 PDFs to ~/Documents/Reading and 4 screenshots to ~/Pictures/Archive.',
        details: [
          { label: 'Files affected', value: '9 items (64 MB)' },
          { label: 'Deletions', value: 'None' },
        ],
        status: 'pending',
        createdAt: 'Just now',
      },
      followUpSuggestions: ['Summarize the largest PDF first', 'Keep screenshots in Downloads'],
    };
  }

  return {
    id: `${idBase}-a`,
    role: 'assistant',
    helper: selectedHelper === 'auto' ? 'research' : selectedHelper,
    timestamp: 'Just now',
    content:
      `Here is a clear breakdown for "${prompt.slice(0, 72)}${prompt.length > 72 ? '…' : ''}":\n• Gathered relevant context from your saved preferences and live sources.\n• Organized the top options side by side with clear next steps.\n• Ready whenever you want me to save a note, draft an email, or set a reminder.`,
    planSteps: [
      {
        id: `${idBase}-s1`,
        label: 'Checked personal preferences in Memory Vault',
        helper: 'memory',
        status: 'done',
      },
      {
        id: `${idBase}-s2`,
        label: 'Synthesized live findings into a concise summary',
        helper: selectedHelper === 'auto' ? 'research' : selectedHelper,
        status: 'done',
      },
    ],
    attachments: [
      {
        id: `att-${Date.now()}`,
        name: 'Me2 Summary Note',
        kind: 'document',
        meta: 'Wireframe preview · Ready to save or share',
      },
    ],
    followUpSuggestions: ['Save this to Memory Vault', 'Email a summary to myself'],
  };
}
