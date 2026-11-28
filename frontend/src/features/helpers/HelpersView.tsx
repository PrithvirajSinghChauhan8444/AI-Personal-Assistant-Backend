import React from 'react';
import { Palette, Settings } from 'lucide-react';
import { Button } from '../../components/ui/Button';
import { SPECIALIST_HELPERS } from '../../data/helpers';
import { useWorkspace } from '../../state/WorkspaceContext';
import { HelperDetailCard } from './HelperDetailCard';

export const HelpersView: React.FC = () => {
  const { submitPrompt, config, setActiveRoute, setConfigTab } = useWorkspace();

  return (
    <section className="me2-scroll flex-1 overflow-y-auto bg-[#F8F9FB] px-5 py-6 sm:px-8">
      <div className="mx-auto max-w-4xl">
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight text-[#12151C]">
              Specialist Helpers
            </h1>
            <p className="mt-1 text-sm text-[#545B68]">
              Me2 coordinates these focused helpers behind the scenes—or you can launch one directly in a click.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setConfigTab('avatars');
                setActiveRoute('config');
              }}
            >
              <Palette className="h-3.5 w-3.5" aria-hidden="true" />
              Customize avatars
            </Button>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setConfigTab('models');
                setActiveRoute('config');
              }}
            >
              <Settings className="h-3.5 w-3.5" aria-hidden="true" />
              Configure models
            </Button>
          </div>
        </header>

        <div className="mt-6 grid grid-cols-1 gap-4 md:grid-cols-2">
          {SPECIALIST_HELPERS.map((helper) => (
            <HelperDetailCard
              key={helper.id}
              helper={helper}
              configuredModel={config.helperModels[helper.id] ?? helper.model}
              onTryPrompt={(prompt) => submitPrompt(prompt, helper.id)}
            />
          ))}
        </div>
      </div>
    </section>
  );
};
