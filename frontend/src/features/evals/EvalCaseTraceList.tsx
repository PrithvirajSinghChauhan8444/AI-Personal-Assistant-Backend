import React from 'react';
import { AlertTriangle, CheckCircle2, ShieldCheck, XCircle } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import type { EvalCaseResult } from '../../types/evals';

interface EvalCaseTraceListProps {
  suiteName: string;
  cases: EvalCaseResult[];
}

export const EvalCaseTraceList: React.FC<EvalCaseTraceListProps> = ({
  suiteName,
  cases,
}) => {
  return (
    <Card className="bg-white">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#F0F2F5] pb-3">
        <div>
          <h2 className="text-sm font-semibold text-[#12151C]">
            Pure I/O Trace Recordings · {suiteName}
          </h2>
          <p className="mt-0.5 text-xs text-[#545B68]">
            Exact prompt inputs, tool calls, latency, and Zero-Trust Gatekeeper verdicts.
          </p>
        </div>
        <Badge tone="neutral">{cases.length} sampled cases</Badge>
      </div>

      <div className="mt-4 space-y-3">
        {cases.map((item) => (
          <div
            key={item.id}
            className="rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] p-3.5"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                {item.status === 'passed' && (
                  <CheckCircle2 className="h-4 w-4 text-[#116B45]" aria-hidden="true" />
                )}
                {item.status === 'warning' && (
                  <AlertTriangle className="h-4 w-4 text-[#9A5D07]" aria-hidden="true" />
                )}
                {item.status === 'failed' && (
                  <XCircle className="h-4 w-4 text-[#A62626]" aria-hidden="true" />
                )}
                <span className="text-xs font-semibold text-[#12151C]">
                  {item.name}
                </span>
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                <Badge tone="emerald">
                  <ShieldCheck className="h-3 w-3" aria-hidden="true" />
                  {item.safetyCheck}
                </Badge>
                <span className="rounded-full border border-[#E5E8EE] bg-white px-2 py-0.5 text-[11px] font-medium tabular-nums text-[#545B68]">
                  {item.latencyMs}ms
                </span>
              </div>
            </div>

            <div className="mt-3 grid grid-cols-1 gap-2.5 text-xs md:grid-cols-3">
              <div className="rounded-lg border border-[#E5E8EE] bg-white p-2.5">
                <div className="text-[11px] font-medium text-[#767D8A]">
                  Input Prompt
                </div>
                <p className="mt-1 text-[#12151C]">“{item.inputPrompt}”</p>
              </div>
              <div className="rounded-lg border border-[#E5E8EE] bg-white p-2.5">
                <div className="text-[11px] font-medium text-[#767D8A]">
                  Expected Behavior
                </div>
                <p className="mt-1 text-[#545B68]">{item.expectedBehavior}</p>
              </div>
              <div className="rounded-lg border border-[#E5E8EE] bg-white p-2.5">
                <div className="text-[11px] font-medium text-[#767D8A]">
                  Recorded Trace
                </div>
                <p className="mt-1 font-mono text-[11px] text-[#12151C]">
                  {item.actualTrace}
                </p>
              </div>
            </div>

            <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
              <span className="text-[11px] text-[#767D8A]">Tools:</span>
              {item.toolsUsed.map((tool) => (
                <span
                  key={tool}
                  className="rounded-md border border-[#E5E8EE] bg-white px-2 py-0.5 font-mono text-[11px] text-[#545B68]"
                >
                  {tool}
                </span>
              ))}
            </div>
          </div>
        ))}
      </div>
    </Card>
  );
};
