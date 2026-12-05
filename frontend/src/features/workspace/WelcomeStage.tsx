import React from 'react';
import { WELCOME_STARTERS, type StarterActionConfig } from '../../data/mockRoutines';
import { useWorkspace } from '../../state/WorkspaceContext';
import { StarterCard } from './StarterCard';

export const WelcomeStage: React.FC = () => {
  const { config, submitPrompt, setActiveRoute } = useWorkspace();
  const firstName = config.userName.trim().split(' ')[0] || 'there';

  const handleSelectStarter = (item: StarterActionConfig) => {
    submitPrompt(item.prompt, item.helper);
  };

  return (
    <div className="me2-scroll flex min-h-0 flex-1 flex-col items-center justify-start overflow-y-auto px-4 py-4 sm:justify-center sm:px-8 sm:py-8">
      <div className="w-full max-w-[740px] text-center">
        <div className="relative mb-1 flex justify-center sm:mb-2">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute top-1/2 left-1/2 h-28 w-28 -translate-x-1/2 -translate-y-1/2 rounded-full bg-[#C5CAE9]/55 blur-xl sm:h-36 sm:w-36"
          />
          <img
            src="/mascots/pip-avatar-planner.png"
            alt="Pip, Me2's planning companion"
            className="me2-pip-float relative h-[104px] w-[104px] object-contain sm:h-[144px] sm:w-[144px]"
          />
        </div>

        <h1 className="text-2xl font-bold tracking-tight text-[#1A237E] sm:text-[32px]">
          Welcome, {firstName}!
        </h1>
        <p className="mt-1 text-sm text-[#4A5068] sm:mt-1.5 sm:text-[15px]">
          How can Me2 help with your day?
        </p>

        <div className="mt-5 grid grid-cols-1 gap-2.5 sm:mt-8 sm:grid-cols-3 sm:gap-3.5">
          {WELCOME_STARTERS.map((item, idx) => (
            <div
              key={item.id}
              className="me2-animate-stagger"
              style={{ animationDelay: `${idx * 45}ms` }}
            >
              <StarterCard item={item} onSelect={handleSelectStarter} />
            </div>
          ))}
        </div>

        <div className="mt-4 flex flex-wrap items-center justify-center gap-2 text-xs text-[#4A5068] sm:mt-5">
          <span>Or jump to:</span>
          <button
            type="button"
            onClick={() => setActiveRoute('daily')}
            className="rounded-full border border-[#C5CAE9] bg-[#E8EAF6]/80 px-3 py-1 font-medium text-[#1A237E] transition-all hover:border-[#9FA8DA] hover:bg-[#D8DCF2] cursor-pointer"
          >
            Morning 60s Brief
          </button>
          <button
            type="button"
            onClick={() => setActiveRoute('approvals')}
            className="rounded-full border border-[#C5CAE9] bg-[#E8EAF6]/80 px-3 py-1 font-medium text-[#1A237E] transition-all hover:border-[#9FA8DA] hover:bg-[#D8DCF2] cursor-pointer"
          >
            Review Pending Approvals
          </button>
        </div>
      </div>
    </div>
  );
};
