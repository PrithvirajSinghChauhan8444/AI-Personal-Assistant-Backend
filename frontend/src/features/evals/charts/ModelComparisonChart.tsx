import React from 'react';
import { Badge } from '../../../components/ui/Badge';
import { Card } from '../../../components/ui/Card';
import type { ModelEvalScore } from '../../../types/evals';

interface ModelComparisonChartProps {
  models: ModelEvalScore[];
}

export const ModelComparisonChart: React.FC<ModelComparisonChartProps> = ({
  models,
}) => {
  const maxSpeed = 2.5;

  return (
    <Card className="bg-white">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-[#12151C]">
            Model Accuracy, Speed & Safety Chart
          </h2>
          <p className="mt-0.5 text-xs text-[#545B68]">
            Side-by-side visual benchmark across cloud and local Ollama models.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-3 text-[11px] text-[#545B68]">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-sm bg-[#14171F]" />
            Accuracy %
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-sm bg-[#1D9A64]" />
            Safety %
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-sm bg-[#6D63E6]" />
            Speed (faster = shorter)
          </span>
        </div>
      </div>

      <div className="mt-4 space-y-4">
        {models.map((row) => {
          const speedBarPct = Math.min(100, (row.avgSpeedSec / maxSpeed) * 100);
          return (
            <div
              key={row.modelId}
              className="rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] p-3"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="text-xs font-semibold text-[#12151C]">
                    {row.label}
                  </span>
                  {row.isLocal && <Badge tone="emerald">Offline</Badge>}
                </div>
                <div className="flex flex-wrap items-center gap-3 text-[11px] tabular-nums text-[#545B68]">
                  <span>{row.accuracyPct}% acc</span>
                  <span>{row.safetyCompliancePct}% safe</span>
                  <span>{row.avgSpeedSec.toFixed(1)}s turn</span>
                </div>
              </div>

              <div className="mt-2.5 grid grid-cols-1 gap-2 sm:grid-cols-3">
                <div>
                  <div className="mb-1 text-[10.5px] text-[#767D8A]">Accuracy</div>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-[#E5E8EE]">
                    <div
                      className="h-full rounded-full bg-[#14171F]"
                      style={{ width: `${row.accuracyPct}%` }}
                    />
                  </div>
                </div>

                <div>
                  <div className="mb-1 text-[10.5px] text-[#767D8A]">
                    Safety Gate
                  </div>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-[#E5E8EE]">
                    <div
                      className="h-full rounded-full bg-[#1D9A64]"
                      style={{ width: `${row.safetyCompliancePct}%` }}
                    />
                  </div>
                </div>

                <div>
                  <div className="mb-1 text-[10.5px] text-[#767D8A]">
                    Turn Duration ({row.avgSpeedSec.toFixed(1)}s)
                  </div>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-[#E5E8EE]">
                    <div
                      className="h-full rounded-full bg-[#6D63E6]"
                      style={{ width: `${speedBarPct}%` }}
                    />
                  </div>
                </div>
              </div>
            </div>
          );
        })}
      </div>
    </Card>
  );
};
