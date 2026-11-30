import React, { useState } from 'react';
import { ArrowRight } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { SpecialistHelper } from '../../types/agent';

interface HelperDetailCardProps {
  helper: SpecialistHelper;
  configuredModel: string;
  onTryPrompt: (prompt: string) => void;
}

export const HelperDetailCard: React.FC<HelperDetailCardProps> = ({
  helper,
  configuredModel,
  onTryPrompt,
}) => {
  const { config } = useWorkspace();
  const [hovered, setHovered] = useState(false);
  const displayName =
    config.agentAppearance.perHelper[helper.id]?.customName?.trim() ||
    helper.name;

  return (
    <Card
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      className="group flex flex-col justify-between bg-white"
    >
      <div>
        <div className="flex items-start justify-between gap-2">
          <div className="flex items-center gap-2.5">
            <HelperAvatar
              helperId={helper.id}
              size="md"
              motion={hovered ? 'active' : 'static'}
            />
            <div>
              <h3 className="text-[15px] font-semibold text-[#12151C]">
                {displayName}
              </h3>
              <span className="font-mono text-[11px] text-[#767D8A]">
                {helper.handle}
              </span>
            </div>
          </div>
          <Badge tone={helper.enabled ? 'emerald' : 'neutral'}>
            {helper.enabled ? 'Active' : 'Paused'}
          </Badge>
        </div>

        <p className="mt-3 text-[13px] leading-relaxed text-[#545B68]">
          {helper.description}
        </p>

        <div className="mt-3.5 space-y-1.5">
          <div className="text-[11px] font-medium text-[#767D8A]">
            One-click tasks
          </div>
          {helper.sampleTasks.map((task) => (
            <button
              key={task}
              type="button"
              onClick={() => onTryPrompt(task)}
              className="flex w-full items-center justify-between gap-2 rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] px-3 py-2 text-left text-xs text-[#12151C] transition-colors hover:border-[#CFD5E0] hover:bg-white cursor-pointer"
            >
              <span className="line-clamp-1">{task}</span>
              <ArrowRight className="h-3.5 w-3.5 shrink-0 text-[#767D8A]" />
            </button>
          ))}
        </div>
      </div>

      <div className="mt-4 flex items-center justify-between border-t border-[#F0F2F5] pt-2.5 text-[11px] text-[#767D8A]">
        <span>Model</span>
        <span className="font-mono text-[#545B68]">{configuredModel}</span>
      </div>
    </Card>
  );
};
