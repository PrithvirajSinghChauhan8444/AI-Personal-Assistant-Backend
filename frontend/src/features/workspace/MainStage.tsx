import React from 'react';
import { useWorkspace } from '../../state/WorkspaceContext';
import { CommandComposer } from './CommandComposer';
import { ConversationThread } from './ConversationThread';
import { WelcomeStage } from './WelcomeStage';

export const MainStage: React.FC = () => {
  const { activeSession } = useWorkspace();

  return (
    <section className="relative flex min-h-0 flex-1 flex-col bg-transparent">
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
