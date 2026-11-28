import React from 'react';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import { Switch } from '../../components/ui/Switch';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { SafetyMode } from '../../types/config';

const MODE_OPTIONS: { id: SafetyMode; title: string; desc: string }[] = [
  {
    id: 'supervised',
    title: 'Supervised (Recommended)',
    desc: 'Reading and searching run instantly. Sending emails, moving files, or submitting forms pause for your 1-click OK.',
  },
  {
    id: 'read_only',
    title: 'Read-Only Safe Mode',
    desc: 'Me2 can look things up and draft summaries, but will never ask or attempt to alter files or send messages.',
  },
  {
    id: 'trusted',
    title: 'Auto-Safe Mode',
    desc: 'Low- and medium-risk everyday tidying runs smoothly while high-impact actions still require approval.',
  },
];

export const SafetyPoliciesPanel: React.FC = () => {
  const { config, setSafetyMode, toggleSafetyRule } = useWorkspace();

  return (
    <div className="space-y-5">
      <Card className="bg-white">
        <div className="flex items-center gap-2">
          <img
            src="/icons/shield-approval.png"
            alt=""
            aria-hidden="true"
            className="h-5 w-5 object-contain"
          />
          <h3 className="text-sm font-semibold text-[#12151C]">
            Zero-Trust Approval Mode
          </h3>
        </div>
        <p className="mt-1 text-xs text-[#545B68]">
          Choose how much independence Me2 has when taking actions on your computer.
        </p>

        <div className="mt-4 grid grid-cols-1 gap-2.5 md:grid-cols-3">
          {MODE_OPTIONS.map((mode) => {
            const active = config.safetyMode === mode.id;
            return (
              <button
                key={mode.id}
                type="button"
                onClick={() => setSafetyMode(mode.id)}
                className={`rounded-xl border p-3.5 text-left transition-colors cursor-pointer ${
                  active
                    ? 'border-[#14171F] bg-[#F8F9FB]'
                    : 'border-[#E5E8EE] bg-white hover:border-[#CFD5E0]'
                }`}
              >
                <div className="text-xs font-semibold text-[#12151C]">
                  {mode.title}
                </div>
                <p className="mt-1.5 text-[11.5px] leading-relaxed text-[#545B68]">
                  {mode.desc}
                </p>
              </button>
            );
          })}
        </div>
      </Card>

      <Card className="bg-white">
        <h3 className="text-sm font-semibold text-[#12151C]">
          Action-by-Action Approval Rules
        </h3>
        <p className="mt-1 text-xs text-[#545B68]">
          Customize which actions pause for your confirmation before running.
        </p>

        <div className="mt-4 divide-y divide-[#F0F2F5]">
          {config.safetyRules.map((rule) => (
            <div
              key={rule.id}
              className="flex flex-wrap items-center justify-between gap-4 py-3 first:pt-0 last:pb-0"
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-xs font-semibold text-[#12151C]">
                    {rule.actionLabel}
                  </span>
                  <Badge
                    tone={
                      rule.risk === 'HIGH'
                        ? 'rose'
                        : rule.risk === 'MEDIUM'
                        ? 'amber'
                        : 'emerald'
                    }
                  >
                    {rule.risk}
                  </Badge>
                  <span className="font-mono text-[11px] text-[#767D8A]">
                    {rule.toolKey}
                  </span>
                </div>
                <p className="mt-1 text-xs text-[#545B68]">{rule.description}</p>
              </div>

              <div className="flex items-center gap-2.5 shrink-0">
                <span className="text-[11px] font-medium text-[#767D8A]">
                  {rule.requireApproval ? 'Ask first' : 'Instant'}
                </span>
                <Switch
                  checked={rule.requireApproval}
                  onChange={() => toggleSafetyRule(rule.id)}
                  label={`Require approval for ${rule.actionLabel}`}
                />
              </div>
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
};
