import type { AgentAppearanceSettings, HelperId } from './agent';
import type { RiskLevel } from './chat';

export type SafetyMode = 'supervised' | 'read_only' | 'trusted';

export interface ModelProviderOption {
  id: string;
  label: string;
  provider: 'Google' | 'Anthropic' | 'OpenAI' | 'Local (Ollama)';
  speedNote: string;
  isLocal: boolean;
}

export interface SafetyPolicyRule {
  id: string;
  actionLabel: string;
  toolKey: string;
  category: 'Email & Calendar' | 'Files & Folders' | 'Browser & Web' | 'System & Apps';
  risk: RiskLevel;
  requireApproval: boolean;
  description: string;
}

export interface ConnectedAccount {
  id: string;
  provider: 'Gmail' | 'Google Calendar' | 'Google Classroom' | 'Telegram' | 'Local Workspace';
  label: string;
  identifier: string;
  status: 'connected' | 'paused' | 'setup_needed';
  lastSync: string;
}

export interface AppConfig {
  userName: string;
  userHandle: string;
  safetyMode: SafetyMode;
  defaultModel: string;
  useLocalOllama: boolean;
  ollamaModel: string;
  proactiveMailWatcher: boolean;
  helperModels: Partial<Record<HelperId, string>>;
  agentAppearance: AgentAppearanceSettings;
  safetyRules: SafetyPolicyRule[];
  connectedAccounts: ConnectedAccount[];
}
