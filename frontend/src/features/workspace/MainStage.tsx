import React from 'react';
import { PanelRightOpen } from 'lucide-react';
import { Button } from '../../components/ui/Button';
import { useWorkspace } from '../../state/WorkspaceContext';
import { CommandComposer } from './CommandComposer';
import { ConversationThread } from './ConversationThread';
import { WelcomeStage } from './WelcomeStage';

export const MainStage: React.FC = () => {
  const { activeSession, historyMode, setHistoryMode } = useWorkspace();

  return (
    <section className="relative flex min-h-0 flex-1 flex-col bg-[#F8F9FB]">
      {!activeSession && historyMode === 'collapsed' && (
        <div className="flex justify-end px-5 pt-4">
          <Button
            variant="secondary"
            size="sm"
            onClick={() => setHistoryMode('compact')}
          >
            <PanelRightOpen className="h-3.5 w-3.5" aria-hidden="true" />
            Chat history
          </Button>
        </div>
      )}

      <div
        key={activeSession ? `thread-${activeSession.id}` : 'welcome-stage'}
        className="me2-animate-view flex min-h-0 flex-1 flex-col"
      >
        {activeSession ? (
          <ConversationThread session={activeSession} />
        ) : (
          <WelcomeStage />
        )}
      </div>

      <CommandComposer />
    </section>
  );
};
