import type { HelperId } from './agent';

export type PlanStepStatus = 'done' | 'running' | 'waiting_approval' | 'pending' | 'declined';

export interface PlanStep {
  id: string;
  label: string;
  helper: HelperId;
  status: PlanStepStatus;
  detail?: string;
}

export type RiskLevel = 'LOW' | 'MEDIUM' | 'HIGH';
export type ApprovalStatus = 'pending' | 'approved' | 'declined';

export interface ApprovalRequest {
  id: string;
  sessionId: string;
  actionTitle: string;
  toolName: string;
  helper: HelperId;
  risk: RiskLevel;
  summary: string;
  details: { label: string; value: string }[];
  status: ApprovalStatus;
  createdAt: string;
}

export interface MessageAttachment {
  id: string;
  name: string;
  kind: 'email_draft' | 'document' | 'calendar' | 'web_snapshot' | 'folder';
  meta: string;
}

export interface ChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  timestamp: string;
  helper?: HelperId;
  planSteps?: PlanStep[];
  approval?: ApprovalRequest;
  attachments?: MessageAttachment[];
  followUpSuggestions?: string[];
}

export type SessionFilterTab = 'all' | 'active' | 'needs_approval' | 'archived';

export interface ChatSession {
  id: string;
  title: string;
  preview: string;
  updatedAtLabel: string;
  updatedAtIso: string;
  status: 'active' | 'needs_approval' | 'completed' | 'archived';
  pinned?: boolean;
  helpers: HelperId[];
  messages: ChatMessage[];
  previewCard?: {
    title: string;
    subtitle: string;
    tag: string;
    tone: 'warm' | 'cool' | 'sage';
  };
}
