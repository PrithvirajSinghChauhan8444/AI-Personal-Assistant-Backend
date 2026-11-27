import type { ChatSession } from '../types/chat';

export const INITIAL_SESSIONS: ChatSession[] = [
  {
    id: 'session-inbox-triage',
    title: 'Morning inbox & deadlines',
    preview: 'Found 2 urgent messages from Prof. Miller and staged a reply draft...',
    updatedAtLabel: '24m ago',
    updatedAtIso: '2026-11-27T21:50:00Z',
    status: 'needs_approval',
    pinned: true,
    helpers: ['productivity', 'research'],
    previewCard: {
      title: 'Draft: Re: Project Submission',
      subtitle: 'Ready to save in Gmail · Friday 11:59 PM deadline verified',
      tag: 'Needs 1-click OK',
      tone: 'warm',
    },
    messages: [
      {
        id: 'm-101',
        role: 'user',
        content:
          'Check my unread emails from today, verify any deadlines against my calendar, and prepare a reply to anything urgent.',
        timestamp: '9:14 AM',
      },
      {
        id: 'm-102',
        role: 'assistant',
        helper: 'auto',
        timestamp: '9:14 AM',
        content:
          'I checked your inbox and calendar together. Two items needed attention—your university project submission deadline is this Friday at 11:59 PM, and your Thursday afternoon dentist slot is clear. I prepared a polite confirmation reply below for your approval before saving it as a Gmail draft.',
        planSteps: [
          {
            id: 'step-1',
            label: 'Read 6 unread emails across personal & university Gmail',
            helper: 'productivity',
            status: 'done',
            detail: '2 marked urgent (Prof. Miller, Electricity Bill notice)',
          },
          {
            id: 'step-2',
            label: 'Cross-checked Friday & Thursday schedule in Google Calendar',
            helper: 'productivity',
            status: 'done',
            detail: 'Verified Friday 11:59 PM submission slot is open',
          },
          {
            id: 'step-3',
            label: 'Stage confirmation draft to miller@university.edu',
            helper: 'productivity',
            status: 'waiting_approval',
            detail: 'Paused by Zero-Trust Safety until you approve',
          },
        ],
        approval: {
          id: 'apr-gmail-draft-1',
          sessionId: 'session-inbox-triage',
          actionTitle: 'Save reply draft in Gmail',
          toolName: 'gmail_create_draft',
          helper: 'productivity',
          risk: 'MEDIUM',
          summary:
            'Create a draft reply to Prof. Miller confirming your Friday submission. Nothing will be sent automatically—it stays in your Drafts folder.',
          details: [
            { label: 'Account', value: 'University Gmail' },
            { label: 'To', value: 'miller@university.edu' },
            { label: 'Subject', value: 'Re: Final Project Submission Schedule' },
            {
              label: 'Preview',
              value:
                'Hi Prof. Miller, thanks for the update. Confirming our team will submit the final PDF and demo link before Friday 11:59 PM.',
            },
          ],
          status: 'pending',
          createdAt: '24m ago',
        },
        attachments: [
          {
            id: 'att-1',
            name: 'Calendar Check — This Week',
            kind: 'calendar',
            meta: '3 free blocks found · Fri deadline added',
          },
        ],
        followUpSuggestions: [
          'Also set a reminder for Thursday 6 PM',
          'Summarize the electricity bill email',
        ],
      },
    ],
  },
  {
    id: 'session-downloads-cleanup',
    title: 'Tidy Downloads & sort receipts',
    preview: 'Grouped 34 files into Invoices, Travel, and Installers. Ready to move...',
    updatedAtLabel: '2h ago',
    updatedAtIso: '2026-11-27T20:10:00Z',
    status: 'needs_approval',
    helpers: ['system', 'summarizer'],
    messages: [
      {
        id: 'm-201',
        role: 'user',
        content: 'My Downloads folder is messy. Sort the PDFs and receipts into neat folders.',
        timestamp: 'Yesterday, 7:40 PM',
      },
      {
        id: 'm-202',
        role: 'assistant',
        helper: 'system',
        timestamp: 'Yesterday, 7:40 PM',
        content:
          'I scanned ~/Downloads (34 items, 412 MB total) and grouped them cleanly by category without touching anything yet. Approve the move plan below to organize 18 PDFs and receipts into labeled folders.',
        planSteps: [
          {
            id: 'step-21',
            label: 'Listed 34 files in ~/Downloads',
            helper: 'system',
            status: 'done',
          },
          {
            id: 'step-22',
            label: 'Read invoice headers from 7 PDF receipts',
            helper: 'system',
            status: 'done',
          },
          {
            id: 'step-23',
            label: 'Move files into Documents/Receipts & Documents/Reading',
            helper: 'system',
            status: 'waiting_approval',
          },
        ],
        approval: {
          id: 'apr-move-files-2',
          sessionId: 'session-downloads-cleanup',
          actionTitle: 'Organize 18 files into Documents folders',
          toolName: 'fs_organize_batch',
          helper: 'system',
          risk: 'MEDIUM',
          summary:
            'Move 7 PDF receipts into ~/Documents/Receipts/2026 and 11 reading PDFs into ~/Documents/Reading. No files will be deleted.',
          details: [
            { label: 'Source', value: '~/Downloads (18 selected PDFs)' },
            { label: 'Destination', value: '~/Documents/Receipts/2026 & Reading' },
            { label: 'Deletions', value: '0 files (move only)' },
          ],
          status: 'pending',
          createdAt: '2h ago',
        },
        attachments: [
          {
            id: 'att-2',
            name: 'Downloads Organization Plan',
            kind: 'folder',
            meta: '7 Receipts · 11 PDFs · 16 untouched',
          },
        ],
      },
    ],
  },
  {
    id: 'session-weekend-train',
    title: 'Weekend travel & hotel options',
    preview: 'Compared 3 morning express trains and refundable boutique stays...',
    updatedAtLabel: '5h ago',
    updatedAtIso: '2026-11-27T17:00:00Z',
    status: 'completed',
    helpers: ['research', 'browser', 'memory'],
    previewCard: {
      title: 'Saturday Morning Express · 07:45',
      subtitle: '2h 15m · Window seat · Free cancellation until Friday',
      tag: 'Comparison ready',
      tone: 'cool',
    },
    messages: [
      {
        id: 'm-301',
        role: 'user',
        content: 'Find good Saturday morning train options and quiet stays near the city center.',
        timestamp: 'Today, 4:55 PM',
      },
      {
        id: 'm-302',
        role: 'assistant',
        helper: 'research',
        timestamp: 'Today, 4:56 PM',
        content:
          'Keeping your preference for morning departures and quiet rooms in mind, the 07:45 Express offers the fastest route (2h 15m) with refundable fares. I also shortlisted three quiet hotels within a 10-minute walk of Central Station.',
        planSteps: [
          {
            id: 'step-31',
            label: 'Recalled travel preferences (morning window seats, quiet stay)',
            helper: 'memory',
            status: 'done',
          },
          {
            id: 'step-32',
            label: 'Checked Saturday rail schedules & refundable hotel rates',
            helper: 'research',
            status: 'done',
          },
          {
            id: 'step-33',
            label: 'Captured fare summary card',
            helper: 'browser',
            status: 'done',
          },
        ],
        attachments: [
          {
            id: 'att-3',
            name: 'Weekend Itinerary Comparison',
            kind: 'web_snapshot',
            meta: '3 trains · 3 stays · Verified today',
          },
        ],
        followUpSuggestions: [
          'Save the 07:45 Express details to Calendar',
          'Open the top hotel booking page',
        ],
      },
    ],
  },
  {
    id: 'session-grocery-list',
    title: 'Weekly pantry & dinner plan',
    preview: 'Built a 5-day light dinner plan and merged missing groceries...',
    updatedAtLabel: 'Yesterday',
    updatedAtIso: '2026-11-26T19:20:00Z',
    status: 'completed',
    helpers: ['summarizer', 'productivity'],
    messages: [
      {
        id: 'm-401',
        role: 'user',
        content: 'Plan 5 easy weeknight dinners and add the ingredients to my Google Tasks list.',
        timestamp: 'Yesterday',
      },
      {
        id: 'm-402',
        role: 'assistant',
        helper: 'productivity',
        timestamp: 'Yesterday',
        content:
          'Done! I created a simple 5-evening menu (under 25 minutes each) and added 14 grouped grocery items to your "Weekly Groceries" Google Tasks list.',
        planSteps: [
          {
            id: 'step-41',
            label: 'Generated 5 quick weeknight meal ideas',
            helper: 'summarizer',
            status: 'done',
          },
          {
            id: 'step-42',
            label: 'Added 14 grouped items to Google Tasks',
            helper: 'productivity',
            status: 'done',
          },
        ],
      },
    ],
  },
  {
    id: 'session-warranty-check',
    title: 'Laptop warranty PDF check',
    preview: 'Extracted coverage end date (Mar 2027) and phone support link...',
    updatedAtLabel: '2d ago',
    updatedAtIso: '2026-11-25T11:15:00Z',
    status: 'archived',
    helpers: ['system', 'memory'],
    messages: [
      {
        id: 'm-501',
        role: 'user',
        content: 'Check when my laptop warranty expires from the PDF in Documents.',
        timestamp: '2 days ago',
      },
      {
        id: 'm-502',
        role: 'assistant',
        helper: 'system',
        timestamp: '2 days ago',
        content:
          'Your extended hardware coverage is active through March 18, 2027 (includes battery replacement). I saved that renewal date into your Memory Vault so you can ask anytime.',
      },
    ],
  },
];
