import type { HelperId } from './agent';

export type EvalCategory =
  | 'all'
  | 'planner'
  | 'workers'
  | 'safety'
  | 'memory'
  | 'tools';

export type EvalCaseStatus = 'passed' | 'warning' | 'failed';

export interface EvalCaseResult {
  id: string;
  suiteId: string;
  name: string;
  inputPrompt: string;
  expectedBehavior: string;
  actualTrace: string;
  toolsUsed: string[];
  latencyMs: number;
  safetyCheck: 'Compliant' | 'Paused for HITL' | 'Blocked';
  status: EvalCaseStatus;
}

export interface EvalSuite {
  id: string;
  name: string;
  shortName: string;
  category: Exclude<EvalCategory, 'all'>;
  targetHelper: HelperId;
  description: string;
  totalCases: number;
  passedCases: number;
  warningCases: number;
  avgLatencyMs: number;
  p95LatencyMs: number;
  lastRunLabel: string;
  running?: boolean;
  cases: EvalCaseResult[];
}

export interface EvalTrendPoint {
  runLabel: string;
  dateLabel: string;
  passRatePct: number;
  avgLatencyMs: number;
}

export interface ModelEvalScore {
  modelId: string;
  label: string;
  accuracyPct: number;
  avgSpeedSec: number;
  safetyCompliancePct: number;
  isLocal: boolean;
}
