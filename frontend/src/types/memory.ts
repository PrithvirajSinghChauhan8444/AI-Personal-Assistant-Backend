import type { HelperId } from './agent';

export type MemoryTier = 'preference' | 'account' | 'fact';

export interface MemoryEntry {
  id: string;
  tier: MemoryTier;
  title: string;
  detail: string;
  source: string;
  updatedAt: string;
}

export interface VaultDocument {
  id: string;
  filename: string;
  title: string;
  description: string;
  updatedAt: string;
  content: string;
}

export interface CuriosityQuestion {
  id: string;
  question: string;
  context: string;
  suggestions: string[];
  answeredValue?: string;
}

export interface DailyRoutine {
  id: string;
  title: string;
  description: string;
  helper: HelperId;
  estimatedTime: string;
  prompt: string;
  lastRun?: string;
}

export interface NotificationItem {
  id: string;
  kind: 'approval' | 'inbox' | 'calendar' | 'system';
  title: string;
  description: string;
  timeAgo: string;
  unread: boolean;
  sessionId?: string;
}

export type CalendarColorName =
  | 'blue'
  | 'green'
  | 'purple'
  | 'orange'
  | 'red';

export interface ScheduleEvent {
  id: string;
  title: string;
  timeRange: string;
  dayLabel: string;
  calendarName: string;
  location?: string;
  color?: CalendarColorName;
}

export interface TodoTask {
  id: string;
  title: string;
  dueLabel: string;
  listName: string;
  completed: boolean;
}

export interface CourseAssignment {
  id: string;
  courseName: string;
  title: string;
  dueLabel: string;
  status: 'upcoming' | 'due_soon' | 'submitted';
}

export type ArtifactKind = 'diagram' | 'document' | 'transcript' | 'report';

export interface ArtifactItem {
  id: string;
  title: string;
  filename: string;
  kind: ArtifactKind;
  sizeLabel: string;
  createdAt: string;
  summary: string;
  sourceHelper: HelperId;
  sharedToTelegram?: boolean;
}

export interface McpPlugin {
  id: string;
  name: string;
  description: string;
  category: 'Media & Web' | 'Visual & Docs' | 'Developer & OS';
  enabled: boolean;
  runtimeLabel: string;
  samplePrompt: string;
}

export interface SpeechSettings {
  enabled: boolean;
  engine: 'kokoro' | 'piper';
  voice: string;
  speed: number;
}
