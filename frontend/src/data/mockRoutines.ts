import type { DailyRoutine } from '../types/memory';

export interface StarterActionConfig {
  id: string;
  title: string;
  description: string;
  helper: 'productivity' | 'system' | 'research';
  prompt: string;
  iconName: 'mail' | 'folder' | 'compass';
  badgeTone: string;
}

export const WELCOME_STARTERS: StarterActionConfig[] = [
  {
    id: 'starter-inbox',
    title: 'Triage inbox & schedule',
    description: 'Spot important emails, check today’s calendar, and stage clean reply drafts.',
    helper: 'productivity',
    prompt: 'Check my unread emails today, highlight urgent deadlines, and prepare reply drafts.',
    iconName: 'mail',
    badgeTone: 'from-[#E5EDFF] to-[#F3E8FF] text-[#3554B8]',
  },
  {
    id: 'starter-files',
    title: 'Organize & read files',
    description: 'Sort messy Downloads, pull dates from PDFs, or summarize saved documents.',
    helper: 'system',
    prompt: 'Scan my Downloads folder, group receipts and documents, and propose a safe cleanup.',
    iconName: 'folder',
    badgeTone: 'from-[#FDEBD3] to-[#FCE7F3] text-[#A25317]',
  },
  {
    id: 'starter-web',
    title: 'Research & web errands',
    description: 'Compare options across the live web, check portals, or summarize long pages.',
    helper: 'research',
    prompt: 'Research and compare the best budget ergonomic desk chairs under $300 with pros and cons.',
    iconName: 'compass',
    badgeTone: 'from-[#E2F6EC] to-[#E6F0FF] text-[#146D48]',
  },
];

export const DAILY_ROUTINES: DailyRoutine[] = [
  {
    id: 'routine-morning-brief',
    title: 'Morning 60-Second Brief',
    description: 'Summarize overnight emails, today’s calendar events, and pending Tasks.',
    helper: 'productivity',
    estimatedTime: '~8 sec',
    prompt: 'Give me my morning brief: unread priority emails, today’s schedule, and top 3 tasks.',
    lastRun: 'Today, 8:30 AM',
  },
  {
    id: 'routine-downloads-tidy',
    title: 'Weekly Downloads Tidy',
    description: 'Categorize stray PDFs, screenshots, and archives before moving anything.',
    helper: 'system',
    estimatedTime: '~5 sec',
    prompt: 'Review my Downloads folder from the past 7 days and group files into a tidy move plan.',
    lastRun: '3 days ago',
  },
  {
    id: 'routine-bill-radar',
    title: 'Bills & Deadlines Radar',
    description: 'Scan recent inbox receipts and syllabi for upcoming payment or submission dates.',
    helper: 'productivity',
    estimatedTime: '~10 sec',
    prompt: 'Scan my recent emails for any upcoming bills, renewals, or deadlines this month.',
    lastRun: 'Yesterday',
  },
  {
    id: 'routine-evening-wrap',
    title: 'Evening Wrap-Up',
    description: 'Recap what Me2 handled today and roll unfinished items to tomorrow.',
    helper: 'summarizer',
    estimatedTime: '~4 sec',
    prompt: 'Summarize what we accomplished today and list open items for tomorrow morning.',
  },
];
