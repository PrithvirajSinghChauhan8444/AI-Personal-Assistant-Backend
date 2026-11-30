import React, { useState } from 'react';
import { CheckCircle2, ChevronDown, ChevronRight, Clock, ShieldAlert, XCircle } from 'lucide-react';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { HELPER_MAP } from '../../data/helpers';
import type { PlanStep } from '../../types/chat';

interface PlanStepListProps {
  steps: PlanStep[];
}

export const PlanStepList: React.FC<PlanStepListProps> = ({ steps }) => {
  const [expanded, setExpanded] = useState(true);

  if (steps.length === 0) return null;

  const doneCount = steps.filter((s) => s.status === 'done').length;

  return (
    <div className="mt-3 rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] px-3.5 py-2.5">
      <button
        type="button"
        onClick={() => setExpanded((prev) => !prev)}
        className="flex w-full items-center justify-between text-left text-xs font-medium text-[#545B68] hover:text-[#12151C] cursor-pointer"
      >
        <span className="flex items-center gap-2">
          {expanded ? (
            <ChevronDown className="h-3.5 w-3.5" aria-hidden="true" />
          ) : (
            <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
          )}
          <span>Me2 task plan</span>
        </span>
        <span className="tabular-nums text-[#767D8A]">
          {doneCount}/{steps.length} complete
        </span>
      </button>

      {expanded && (
        <ul className="mt-2.5 space-y-2 border-t border-[#E5E8EE] pt-2.5">
          {steps.map((step) => {
            const helper = HELPER_MAP[step.helper] ?? HELPER_MAP.auto;
            return (
              <li key={step.id} className="flex items-start gap-2.5 text-xs">
                <span className="mt-0.5 shrink-0">
                  {step.status === 'done' && (
                    <CheckCircle2 className="h-4 w-4 text-[#116B45]" aria-hidden="true" />
                  )}
                  {step.status === 'waiting_approval' && (
                    <ShieldAlert className="h-4 w-4 text-[#9A5D07]" aria-hidden="true" />
                  )}
                  {step.status === 'declined' && (
                    <XCircle className="h-4 w-4 text-[#A62626]" aria-hidden="true" />
                  )}
                  {(step.status === 'pending' || step.status === 'running') && (
                    <Clock className="h-4 w-4 text-[#6D63E6]" aria-hidden="true" />
                  )}
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="font-medium text-[#12151C]">{step.label}</span>
                    <span className="inline-flex items-center gap-1 rounded-full bg-white px-2 py-0.5 text-[11px] text-[#545B68] border border-[#E5E8EE]">
                      <HelperAvatar
                        helperId={step.helper}
                        size="xs"
                        motion={
                          step.status === 'running'
                            ? 'active'
                            : step.status === 'waiting_approval'
                              ? 'alert'
                              : 'static'
                        }
                      />
                      {helper.shortLabel}
                    </span>
                  </div>
                  {step.detail && (
                    <p className="mt-0.5 text-[11.5px] text-[#767D8A]">{step.detail}</p>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
};
