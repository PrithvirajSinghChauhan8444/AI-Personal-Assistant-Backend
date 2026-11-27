import React, { useEffect, useRef } from 'react';
import { ArrowLeft, PanelRightOpen, ShieldCheck } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { ChatSession } from '../../types/chat';
import { MessageBubble } from './MessageBubble';

interface ConversationThreadProps {
  session: ChatSession;
}

export const ConversationThread: React.FC<ConversationThreadProps> = ({
  session,
}) => {
  const {
    createNewChat,
    resolveApproval,
    submitPrompt,
    historyMode,
    setHistoryMode,
    config,
  } = useWorkspace();

  const bottomRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [session.messages.length]);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <header className="flex items-center justify-between gap-3 border-b border-[#E5E8EE] bg-white/80 px-5 py-3 backdrop-blur-sm">
        <div className="flex min-w-0 items-center gap-2.5">
          <button
            type="button"
            onClick={createNewChat}
            title="Back to Home"
            aria-label="Back to welcome stage"
            className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[#E5E8EE] bg-white text-[#545B68] hover:bg-[#F8F9FB] hover:text-[#12151C] cursor-pointer"
          >
            <ArrowLeft className="h-4 w-4" />
          </button>
          <div className="min-w-0">
            <h2 className="truncate text-sm font-semibold text-[#12151C]">
              {session.title}
            </h2>
            <div className="mt-0.5 flex items-center gap-1.5">
              <div className="flex -space-x-1">
                {session.helpers.map((h) => (
                  <HelperAvatar key={h} helperId={h} size="xs" />
                ))}
              </div>
              <span className="text-[11.5px] text-[#767D8A]">
                Updated {session.updatedAtLabel}
              </span>
            </div>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <Badge
            tone={config.safetyMode === 'supervised' ? 'emerald' : 'neutral'}
            className="hidden sm:inline-flex"
          >
            <ShieldCheck className="h-3 w-3" aria-hidden="true" />
            {config.safetyMode === 'supervised'
              ? 'Supervised'
              : config.safetyMode === 'read_only'
              ? 'Read-Only'
              : 'Trusted'}
          </Badge>

          {historyMode === 'collapsed' && (
            <Button
              variant="secondary"
              size="sm"
              onClick={() => setHistoryMode('compact')}
            >
              <PanelRightOpen className="h-3.5 w-3.5" aria-hidden="true" />
              <span className="hidden sm:inline">History</span>
            </Button>
          )}
        </div>
      </header>

      <div className="me2-scroll flex-1 overflow-y-auto px-5 py-6 sm:px-8">
        <div className="mx-auto max-w-2xl space-y-6">
          {session.messages.map((message) => (
            <MessageBubble
              key={message.id}
              message={message}
              onApprove={(approvalId) =>
                resolveApproval(session.id, approvalId, 'approved')
              }
              onDecline={(approvalId) =>
                resolveApproval(session.id, approvalId, 'declined')
              }
              onFollowUp={(prompt) => submitPrompt(prompt)}
            />
          ))}
          <div ref={bottomRef} />
        </div>
      </div>
    </div>
  );
};
