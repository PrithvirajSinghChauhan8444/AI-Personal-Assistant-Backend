export type HelperId =
  | 'auto'
  | 'productivity'
  | 'research'
  | 'browser'
  | 'system'
  | 'memory'
  | 'curiosity'
  | 'summarizer';

export interface SpecialistHelper {
  id: HelperId;
  handle: string;
  name: string;
  shortLabel: string;
  tagline: string;
  description: string;
  accentBg: string;
  accentText: string;
  accentDot: string;
  enabled: boolean;
  model: string;
  sampleTasks: string[];
}
