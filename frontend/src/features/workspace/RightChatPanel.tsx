import React, { useState } from 'react';
import { Maximize2, MessageSquare, PanelRightClose, Plus } from 'lucide-react';
import { Me2Emblem } from '../../components/ui/Me2Emblem';
import { WELCOME_STARTERS } from '../../data/mockRoutines';
import { useWorkspace } from '../../state/WorkspaceContext';
import { CommandComposer } from './CommandComposer';
import { ConversationThread } from './ConversationThread';

export const RightChatPanel: React.FC = () => {
  const {
    activeSession,
    setActiveRoute,
    setHistoryMode,
    historyMode,
    submitPrompt,
    clearActiveSession,
  } = useWorkspace();

  const [collapsed, setCollapsed] = useState(false);

  const handleOpenFullChat = () => {
    if (historyMode === 'expanded') {
      setHistoryMode('compact');
    }
    setActiveRoute('home');
  };

  if (collapsed) {
    return (
      <div className="hidden lg:flex flex-col items-center rounded-[24px] bg-white py-3 px-1.5 shadow-[0_2px_14px_rgba(15,23,42,0.024)]">
        <button
          type="button"
          onClick={() => setCollapsed(false)}
          title="Open Me2 Chat panel"
          aria-label="Open Me2 Chat panel"
          className="flex flex-col items-center gap-2 rounded-2xl bg-[#EFF3EE] px-2 py-3 text-[#18231C] transition-colors hover:bg-[#E3EFE4] cursor-pointer"
        >
          <MessageSquare className="h-4 w-4 text-[#1E3B2B]" />
          <span className="[writing-mode:vertical-rl] rotate-180 text-[11px] font-semibold tracking-wide">
            Me2 Chat
          </span>
        </button>
      </div>
    );
  }

  return (
    <aside
      aria-label="Me2 Assistant side panel"
      className="me2-animate-drawer-right hidden lg:flex h-full w-[288px] xl:w-[316px] shrink-0 flex-col overflow-hidden rounded-[24px] bg-white shadow-[0_2px_14px_rgba(15,23,42,0.03),0_1px_2px_rgba(15,23,42,0.02)]"
    >
      {/* Docked Chat Panel Header */}
      <div className="flex shrink-0 items-center justify-between gap-2 bg-white px-4 py-3">
        <div className="flex min-w-0 items-center gap-2">
          <Me2Emblem variant="mark" className="h-5 w-5 shrink-0" />
          <span className="truncate text-xs font-bold text-[#18231C]">
            {activeSession ? activeSession.title : 'Me2 Assistant'}
          </span>
        </div>

        <div className="flex shrink-0 items-center gap-1">
          {activeSession && (
            <button
              type="button"
              onClick={clearActiveSession}
              title="New chat in panel"
              aria-label="New chat in panel"
              className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[#4A5068] hover:bg-[#E8EAF6] hover:text-[#1A237E] cursor-pointer"
            >
              <Plus className="h-3.5 w-3.5" />
            </button>
          )}
          <button
            type="button"
            onClick={handleOpenFullChat}
            title="Expand to full Home chat"
            aria-label="Expand to full Home chat"
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[#4A5068] hover:bg-[#E8EAF6] hover:text-[#1A237E] cursor-pointer"
          >
            <Maximize2 className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={() => setCollapsed(true)}
            title="Minimize chat panel"
            aria-label="Minimize chat panel"
            className="inline-flex h-7 w-7 items-center justify-center rounded-lg text-[#4A5068] hover:bg-[#E8EAF6] hover:text-[#1A237E] cursor-pointer"
          >
            <PanelRightClose className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {/* Chat Body */}
      <div className="flex min-h-0 flex-1 flex-col">
        {activeSession ? (
          <ConversationThread session={activeSession} compact />
        ) : (
          <div className="me2-scroll flex min-h-0 flex-1 flex-col justify-center overflow-y-auto px-4 py-5">
            <div className="text-center">
              <div className="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-[#E6EFE6]">
                <img
                  src="/mascots/pip-avatar-planner.png"
                  alt="Pip"
                  className="h-11 w-11 object-contain"
                />
              </div>
              <h3 className="mt-2.5 text-sm font-bold text-[#18231C]">
                Ask Me2 from here
              </h3>
              <p className="mt-1 text-xs leading-relaxed text-[#6E7B73]">
                Keep working on this tab while chatting with your assistant.
              </p>
            </div>

            <div className="mt-4 space-y-2">
              {WELCOME_STARTERS.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => submitPrompt(item.prompt, item.helper)}
                  className="w-full rounded-2xl bg-[#F4F6F2] p-2.5 text-left transition-colors hover:bg-[#E7EFE7] cursor-pointer"
                >
                  <div className="text-xs font-semibold text-[#18231C]">
                    {item.title}
                  </div>
                  <div className="mt-0.5 line-clamp-1 text-[11px] text-[#5B6860]">
                    {item.description}
                  </div>
                </button>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Compact Composer */}
      <div className="shrink-0 bg-white">
        <CommandComposer compact />
      </div>
    </aside>
  );
};
