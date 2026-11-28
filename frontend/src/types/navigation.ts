export type NavRoute =
  | 'home'
  | 'daily'
  | 'schedule'
  | 'artifacts'
  | 'approvals'
  | 'helpers'
  | 'memory'
  | 'integrations'
  | 'evals'
  | 'config';

export type HistoryPanelMode = 'compact' | 'expanded' | 'collapsed';

export type ConfigTab = 'general' | 'avatars' | 'models' | 'safety' | 'accounts';

export type MemoryTab = 'entries' | 'vault' | 'curiosity';
