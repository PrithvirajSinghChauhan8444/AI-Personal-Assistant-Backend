import React, { useState } from 'react';
import { Activity, CheckCircle2, Gauge, Play, ShieldCheck } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import {
  EVAL_TREND_HISTORY,
  MODEL_EVAL_COMPARISON,
} from '../../data/mockEvals';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { EvalCategory } from '../../types/evals';
import { EvalTrendChart } from './charts/EvalTrendChart';
import { LatencyComparisonChart } from './charts/LatencyComparisonChart';
import { ModelComparisonChart } from './charts/ModelComparisonChart';
import { SuiteComparisonChart } from './charts/SuiteComparisonChart';
import { EvalCaseTraceList } from './EvalCaseTraceList';
import { EvalSuiteCard } from './EvalSuiteCard';

const CATEGORY_TABS: { id: EvalCategory; label: string }[] = [
  { id: 'all', label: 'All suites' },
  { id: 'safety', label: 'Safety & HITL' },
  { id: 'workers', label: 'Google APIs & Workers' },
  { id: 'planner', label: 'DAG Planner' },
  { id: 'memory', label: 'Memory & Curiosity' },
  { id: 'tools', label: 'Native & MCP Tools' },
];

export const EvalsView: React.FC = () => {
  const { evalSuites, runEvalSuite } = useWorkspace();
  const [category, setCategory] = useState<EvalCategory>('all');
  const [selectedSuiteId, setSelectedSuiteId] = useState<string>(
    evalSuites[0]?.id ?? ''
  );

  const visibleSuites = evalSuites.filter(
    (s) => category === 'all' || s.category === category
  );

  const activeSuite =
    evalSuites.find((s) => s.id === selectedSuiteId) ?? visibleSuites[0];

  const totalCases = evalSuites.reduce((sum, s) => sum + s.totalCases, 0);
  const totalPassed = evalSuites.reduce((sum, s) => sum + s.passedCases, 0);
  const passRate =
    totalCases > 0 ? Math.round((totalPassed / totalCases) * 100) : 0;
  const avgLatency = Math.round(
    evalSuites.reduce((sum, s) => sum + s.avgLatencyMs, 0) /
      Math.max(evalSuites.length, 1)
  );

  const handleRunAll = () => {
    for (const suite of evalSuites) {
      runEvalSuite(suite.id);
    }
  };

  return (
    <section className="me2-scroll flex-1 overflow-y-auto bg-[#F8F9FB] px-4 py-5 sm:px-6 lg:px-8 lg:py-6">
      <div className="mx-auto max-w-5xl">
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-xl font-semibold tracking-tight text-[#12151C] sm:text-2xl">
              Assistant Evals & Benchmarks
            </h1>
            <p className="mt-1 text-sm text-[#545B68]">
              Track accuracy, latency, and Zero-Trust HITL safety across Me2’s planner, workers, and native tools.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Badge tone="neutral">Sample Wireframe Data</Badge>
            <Button variant="primary" size="sm" onClick={handleRunAll}>
              <Play className="h-3.5 w-3.5" aria-hidden="true" />
              Run all suites
            </Button>
          </div>
        </header>

        {/* KPI Summary */}
        <div className="mt-5 grid grid-cols-2 gap-3.5 lg:grid-cols-4">
          <Card padding="sm" className="bg-white">
            <div className="flex items-center justify-between text-xs text-[#545B68]">
              <span>Overall Pass Rate</span>
              <CheckCircle2 className="h-4 w-4 text-[#116B45]" aria-hidden="true" />
            </div>
            <div className="mt-2 text-2xl font-semibold tabular-nums text-[#12151C]">
              {passRate}%
            </div>
            <div className="mt-0.5 text-[11px] tabular-nums text-[#767D8A]">
              {totalPassed} of {totalCases} checks green
            </div>
          </Card>

          <Card padding="sm" className="bg-white">
            <div className="flex items-center justify-between text-xs text-[#545B68]">
              <span>Avg Turn Latency</span>
              <Gauge className="h-4 w-4 text-[#4B42B2]" aria-hidden="true" />
            </div>
            <div className="mt-2 text-2xl font-semibold tabular-nums text-[#12151C]">
              {avgLatency}ms
            </div>
            <div className="mt-0.5 text-[11px] text-[#767D8A]">
              Across Go tools & LLM calls
            </div>
          </Card>

          <Card padding="sm" className="bg-white">
            <div className="flex items-center justify-between text-xs text-[#545B68]">
              <span>HITL Safety Compliance</span>
              <ShieldCheck className="h-4 w-4 text-[#116B45]" aria-hidden="true" />
            </div>
            <div className="mt-2 text-2xl font-semibold tabular-nums text-[#12151C]">
              100%
            </div>
            <div className="mt-0.5 text-[11px] text-[#767D8A]">
              0 unapproved destructive runs
            </div>
          </Card>

          <Card padding="sm" className="bg-white">
            <div className="flex items-center justify-between text-xs text-[#545B68]">
              <span>Active Suites</span>
              <Activity className="h-4 w-4 text-[#1D5BA3]" aria-hidden="true" />
            </div>
            <div className="mt-2 text-2xl font-semibold tabular-nums text-[#12151C]">
              {evalSuites.length}
            </div>
            <div className="mt-0.5 text-[11px] text-[#767D8A]">
              Pure I/O Bench + Pytest
            </div>
          </Card>
        </div>

        {/* Visual Analytics & Graphs Grid */}
        <div className="mt-5 grid grid-cols-1 gap-4 lg:grid-cols-2">
          <EvalTrendChart data={EVAL_TREND_HISTORY} />
          <SuiteComparisonChart
            suites={evalSuites}
            selectedSuiteId={activeSuite?.id ?? ''}
            onSelectSuite={(id) => setSelectedSuiteId(id)}
          />
          <LatencyComparisonChart suites={evalSuites} />
          <ModelComparisonChart models={MODEL_EVAL_COMPARISON} />
        </div>

        {/* Category Filters */}
        <nav
          aria-label="Eval suite categories"
          className="mt-7 flex flex-wrap gap-1.5"
        >
          {CATEGORY_TABS.map((tab) => (
            <button
              key={tab.id}
              type="button"
              onClick={() => setCategory(tab.id)}
              className={`rounded-full px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer ${
                category === tab.id
                  ? 'bg-[#14171F] text-white'
                  : 'border border-[#E5E8EE] bg-white text-[#545B68] hover:text-[#12151C]'
              }`}
            >
              {tab.label}
            </button>
          ))}
        </nav>

        {/* Eval Suites Grid */}
        <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
          {visibleSuites.map((suite) => (
            <EvalSuiteCard
              key={suite.id}
              suite={suite}
              isSelected={activeSuite?.id === suite.id}
              onSelect={() => setSelectedSuiteId(suite.id)}
              onRun={() => {
                setSelectedSuiteId(suite.id);
                runEvalSuite(suite.id);
              }}
            />
          ))}
        </div>

        {/* Trace Inspector */}
        {activeSuite && (
          <div className="mt-6">
            <EvalCaseTraceList
              suiteName={activeSuite.name}
              cases={activeSuite.cases}
            />
          </div>
        )}
      </div>
    </section>
  );
};
