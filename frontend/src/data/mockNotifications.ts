import type { NotificationItem } from '../types/memory';

export const INITIAL_NOTIFICATIONS: NotificationItem[] = [
  {
    id: 'notif-1',
    kind: 'approval',
    title: 'Reply draft ready for Prof. Miller',
    description: 'Needs your 1-click OK to save in University Gmail Drafts.',
    timeAgo: '24m ago',
    unread: true,
    sessionId: 'session-inbox-triage',
  },
  {
    id: 'notif-2',
    kind: 'approval',
    title: 'Downloads cleanup plan ready (18 PDFs)',
    description: 'Previewed move into Documents/Receipts & Reading with 0 deletions.',
    timeAgo: '2h ago',
    unread: true,
    sessionId: 'session-downloads-cleanup',
  },
  {
    id: 'notif-3',
    kind: 'inbox',
    title: 'Proactive Mail Watcher: Electricity bill due Dec 3',
    description: 'Detected a $64.20 statement in Personal Gmail. Want to add a calendar reminder?',
    timeAgo: '3h ago',
    unread: true,
  },
  {
    id: 'notif-4',
    kind: 'calendar',
    title: 'Project Submission due Friday 11:59 PM',
    description: 'Verified against your syllabus and added to your weekly timeline.',
    timeAgo: '5h ago',
    unread: false,
    sessionId: 'session-inbox-triage',
  },
];
