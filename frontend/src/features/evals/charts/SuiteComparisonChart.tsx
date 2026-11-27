import React from 'react';
import { Card } from '../../../components/ui/Card';
import type { EvalSuite } from '../../../types/evals';

interface SuiteComparisonChartProps {
  suites: EvalSuite[];
  selectedSuiteId: string;
  onSelectSuite: (id: string) => void;
}

export const SuiteComparisonChart: React.FC<SuiteComparisonChartProps> = ({
  suites,
  selectedSuiteId,
  onSelectSuite,
}) => {
  return (
    <Card className="bg-white">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-[#12151C]">
            Suite Pass / Warning Breakdown
          </h2>
          <p className="mt-0.5 text-xs text-[#545B68]">
            Click any bar to inspect that suite’s recorded traces below.
          </p>
        </div>

        <div className="flex items-center gap-3 text-[11px] text-[#545B68]">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-sm bg-[#1D9A64]" />
            Passed
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-sm bg-[#D98816]" />
            Warning
          </span>
        </div>
      </div>

      <div className="mt-4 space-y-3">
        {suites.map((suite) => {
          const passPct = (suite.passedCases / suite.totalCases) * 100;
          const warnPct = (suite.warningCases / suite.totalCases) * 100;
          const failPct = Math.max(0, 100 - passPct - warnPct);
          const isSelected = suite.id === selectedSuiteId;

          return (
            <button
              key={suite.id}
              type="button"
              onClick={() => onSelectSuite(suite.id)}
              className={`block w-full rounded-xl border p-2.5 text-left transition-colors cursor-pointer ${
                isSelected
                  ? 'border-[#14171F] bg-[#F8F9FB]'
                  : 'border-transparent hover:border-[#E5E8EE] hover:bg-[#FAFBFD]'
              }`}
            >
              <div className="flex items-center justify-between gap-2 text-xs">
                <span className="font-semibold text-[#12151C]">
                  {suite.shortName}
                </span>
                <span className="tabular-nums text-[#545B68]">
                  {suite.passedCases}/{suite.totalCases} passed (
                  {Math.round(passPct)}%)
                </span>
              </div>

              <div className="mt-1.5 flex h-3 w-full overflow-hidden rounded-full bg-[#F0F2F5]">
                <div
                  className="h-full bg-[#1D9A64] transition-all duration-300"
                  style={{ width: `${passPct}%` }}
                />
                {warnPct > 0 && (
                  <div
                    className="h-full bg-[#D98816] transition-all duration-300"
                    style={{ width: `${warnPct}%` }}
                  />
                )}
                {failPct > 0 && (
                  <div
                    className="h-full bg-[#C93B3B] transition-all duration-300"
                    style={{ width: `${failPct}%` }}
                  />
                )}
              </div>
            </button>
          );
        })}
      </div>
    </Card>
  );
};
