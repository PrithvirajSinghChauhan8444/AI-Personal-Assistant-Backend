import React from 'react';
import { WELCOME_STARTERS, type StarterActionConfig } from '../../data/mockRoutines';
import { useWorkspace } from '../../state/WorkspaceContext';
import { StarterCard } from './StarterCard';
import { WeekPulseCard } from './WeekPulseCard';

export const WelcomeStage: React.FC = () => {
  const { config, submitPrompt } = useWorkspace();
  const firstName = config.userName.trim().split(' ')[0] || 'there';

  const handleSelectStarter = (item: StarterActionConfig) => {
    submitPrompt(item.prompt, item.helper);
  };

  return (
    <div className="me2-scroll flex min-h-0 flex-1 flex-col items-center justify-start overflow-y-auto px-4 py-4 sm:px-8 sm:py-8">
      <div className="my-auto w-full max-w-[780px] text-center">
        <div className="relative mb-1 flex justify-center sm:mb-2">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute top-1/2 left-1/2 h-28 w-28 -translate-x-1/2 -translate-y-1/2 rounded-full bg-[#C5CAE9]/55 blur-xl sm:h-36 sm:w-36"
          />
          <img
            src="/mascots/pip-avatar-planner.png"
            alt="Pip, Me2's planning companion"
            className="me2-pip-float relative h-[96px] w-[96px] object-contain sm:h-[120px] sm:w-[120px]"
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

        <WeekPulseCard />
      </div>
    </div>
  );
};
