export type HelperId =
  | 'auto'
  | 'productivity'
  | 'research'
  | 'browser'
  | 'system'
  | 'memory'
  | 'curiosity'
  | 'summarizer';

export type AvatarPackId = 'spirit_totems' | 'desk_bots' | 'frosted_icons';
export type AvatarFrameShape = 'circle' | 'squircle' | 'cutout';
export type AvatarTintId =
  | 'default'
  | 'iris'
  | 'sky'
  | 'mint'
  | 'amber'
  | 'violet'
  | 'rose'
  | 'obsidian';

export interface HelperVisualConfig {
  pack?: AvatarPackId;
  tint?: AvatarTintId;
  shape?: AvatarFrameShape;
  customName?: string;
  customImageUrl?: string;
}

export interface AgentAppearanceSettings {
  globalPack: AvatarPackId;
  globalShape: AvatarFrameShape;
  showSeatedCompanion: boolean;
  followActiveHelper: boolean;
  perHelper: Partial<Record<HelperId, HelperVisualConfig>>;
}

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
