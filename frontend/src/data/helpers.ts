import type { HelperId, SpecialistHelper } from '../types/agent';

export const SPECIALIST_HELPERS: SpecialistHelper[] = [
  {
    id: 'auto',
    handle: '@me2',
    name: 'Smart Planner',
    shortLabel: 'Auto',
    tagline: 'Automatically picks and coordinates the right helpers',
    description:
      'Breaks everyday requests into clear steps and brings in the right specialists without you having to choose.',
    accentBg: 'bg-[#EEECFC]',
    accentText: 'text-[#4B42B2]',
    accentDot: 'bg-[#6D63E6]',
    enabled: true,
    model: 'google:gemini-2.5-flash',
    sampleTasks: [
      'Check my morning emails, list today’s priorities, and block focus time',
      'Find the latest electric bill PDF and add its due date to my calendar',
    ],
  },
  {
    id: 'productivity',
    handle: '@productivity',
    name: 'Inbox & Schedule',
    shortLabel: 'Inbox',
    tagline: 'Gmail triage, reply drafts, Calendar events & Tasks',
    description:
      'Reads unread mail, spots upcoming deadlines, drafts polite replies for your review, and manages your schedule.',
    accentBg: 'bg-[#E8F3FF]',
    accentText: 'text-[#1D5BA3]',
    accentDot: 'bg-[#2E7AD1]',
    enabled: true,
    model: 'google:gemini-3.5-flash-lite',
    sampleTasks: [
      'Summarize unread emails from today and draft replies to urgent ones',
      'Schedule a 30-minute dentist reminder for next Tuesday at 10 AM',
    ],
  },
  {
    id: 'research',
    handle: '@research',
    name: 'Web & Research',
    shortLabel: 'Research',
    tagline: 'Live web answers, comparisons & source summaries',
    description:
      'Searches the live web, reads long articles or guides, and gives you clear, cited takeaways.',
    accentBg: 'bg-[#E6F6EE]',
    accentText: 'text-[#116B45]',
    accentDot: 'bg-[#1D9A64]',
    enabled: true,
    model: 'google:gemini-3.5-flash',
    sampleTasks: [
      'Compare the best train or flight options for this weekend',
      'Summarize the main points of this warranty PDF vs online return policy',
    ],
  },
  {
    id: 'browser',
    handle: '@browser',
    name: 'Web Errands',
    shortLabel: 'Browser',
    tagline: 'Fills web forms, checks portals & captures snapshots',
    description:
      'Opens real web pages on your behalf to check order statuses, fill repetitive forms, or save snapshots.',
    accentBg: 'bg-[#FEF3DC]',
    accentText: 'text-[#9A5D07]',
    accentDot: 'bg-[#D98816]',
    enabled: true,
    model: 'google:gemini-2.5-flash',
    sampleTasks: [
      'Check the portal for my submitted reimbursement status and take a screenshot',
      'Look up tonight’s movie showtimes nearby and hold the link',
    ],
  },
  {
    id: 'system',
    handle: '@system',
    name: 'Files & Desktop',
    shortLabel: 'Files',
    tagline: 'Organize folders, read PDFs/sheets & manage local files',
    description:
      'Finds messy files in Downloads, reads PDFs/Word docs/spreadsheets, transcribes voice notes, and tidies folders safely.',
    accentBg: 'bg-[#F2EFFB]',
    accentText: 'text-[#5A3EA8]',
    accentDot: 'bg-[#7A5AF8]',
    enabled: true,
    model: 'google:gemini-3.5-flash',
    sampleTasks: [
      'Sort my Downloads folder by document type and show me what can be archived',
      'Read the PDF invoice I just saved and extract the total and due date',
    ],
  },
  {
    id: 'memory',
    handle: '@memory',
    name: 'Memory Vault',
    shortLabel: 'Memory',
    tagline: 'Remembers your preferences, contacts & recurring rules',
    description:
      'Keeps your personal preferences—like which email account is for work vs. personal—so you never repeat yourself.',
    accentBg: 'bg-[#FCEEF3]',
    accentText: 'text-[#9F2957]',
    accentDot: 'bg-[#D6457C]',
    enabled: true,
    model: 'google:gemini-3.5-flash-lite',
    sampleTasks: [
      'Remember that I prefer morning meetings before 11:30 AM',
      'Show what preferences you currently remember about my accounts',
    ],
  },
  {
    id: 'curiosity',
    handle: '@curiosity',
    name: 'Proactive Discovery',
    shortLabel: 'Discovery',
    tagline: 'Learns your daily setup & suggests helpful shortcuts',
    description:
      'Quietly notices your frequent folders, apps, and routines so Me2 adapts smoothly to how you actually use your computer.',
    accentBg: 'bg-[#EEF5F7]',
    accentText: 'text-[#285C6B]',
    accentDot: 'bg-[#3C8397]',
    enabled: true,
    model: 'google:gemini-3.5-flash',
    sampleTasks: [
      'Audit my frequent desktop folders and suggest one-click cleanup routines',
    ],
  },
  {
    id: 'summarizer',
    handle: '@summarizer',
    name: 'Daily Briefings',
    shortLabel: 'Briefings',
    tagline: 'Turns long threads, docs & recordings into crisp summaries',
    description:
      'Distills multi-step updates, long email chains, or audio recordings into concise bullet points and clear next steps.',
    accentBg: 'bg-[#F3F4F6]',
    accentText: 'text-[#374151]',
    accentDot: 'bg-[#6B7280]',
    enabled: true,
    model: 'google:gemini-3.5-flash-lite',
    sampleTasks: [
      'Give me a 60-second evening wrap-up of everything handled today',
    ],
  },
];

export const HELPER_MAP: Record<HelperId, SpecialistHelper> = SPECIALIST_HELPERS.reduce(
  (acc, item) => {
    acc[item.id] = item;
    return acc;
  },
  {} as Record<HelperId, SpecialistHelper>
);
