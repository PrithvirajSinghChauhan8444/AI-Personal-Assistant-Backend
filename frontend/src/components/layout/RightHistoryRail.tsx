import React from 'react';
import { X } from 'lucide-react';
import { CompactSessionItem } from '../../features/history/CompactSessionItem';
import { CreateChatButton } from '../../features/history/CreateChatButton';
import { HistoryHeader } from '../../features/history/HistoryHeader';
import { HistorySearch } from '../../features/history/HistorySearch';
import { useWorkspace } from '../../state/WorkspaceContext';

interface RightHistoryRailProps {
  isMobileDrawer?: boolean;
  onCloseMobile?: () => void;
}

export const RightHistoryRail: React.FC<RightHistoryRailProps> = ({
  isMobileDrawer = false,
  onCloseMobile,
}) => {
  const {
    sessions,
    activeSessionId,
    selectSession,
    createNewChat,
    historyMode,
    setHistoryMode,
    historySearch,
    setHistorySearch,
    checkedSessionIds,
    toggleSessionChecked,
    clearCheckedSessions,
    archiveSessions,
    deleteSessions,
  } = useWorkspace();

  const visibleSessions = sessions.filter((s) => {
    if (s.status === 'archived') return false;
    if (!historySearch.trim()) return true;
    const q = historySearch.toLowerCase();
    return (
      s.title.toLowerCase().includes(q) || s.preview.toLowerCase().includes(q)
    );
  });

  return (
    <aside className="flex h-full w-[300px] lg:w-[276px] xl:w-[312px] shrink-0 flex-col border-l border-[#E5E8EE] bg-white">
      {isMobileDrawer && (
        <div className="flex items-center justify-end border-b border-[#F0F2F5] px-4 py-2 lg:hidden">
          <button
            type="button"
            onClick={onCloseMobile}
            aria-label="Close chat history"
            className="rounded-lg p-1 text-[#545B68] hover:bg-[#F0F2F5] cursor-pointer"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      <HistoryHeader
        mode={historyMode}
        totalCount={visibleSessions.length}
        onToggleExpand={() => {
          onCloseMobile?.();
          setHistoryMode('expanded');
        }}
        onCollapse={() => setHistoryMode('collapsed')}
      />

      <HistorySearch
        query={historySearch}
        onQueryChange={setHistorySearch}
        checkedCount={checkedSessionIds.length}
        onArchiveChecked={() => archiveSessions(checkedSessionIds)}
        onDeleteChecked={() => deleteSessions(checkedSessionIds)}
        onClearChecked={clearCheckedSessions}
      />

      <div className="me2-scroll flex-1 space-y-1.5 overflow-y-auto px-3 pb-3">
        {visibleSessions.length === 0 ? (
          <div className="rounded-2xl border border-dashed border-[#E5E8EE] p-6 text-center text-xs text-[#767D8A]">
            No conversations match your search.
          </div>
        ) : (
          visibleSessions.map((session) => (
            <CompactSessionItem
              key={session.id}
              session={session}
              isActive={activeSessionId === session.id}
              isChecked={checkedSessionIds.includes(session.id)}
              onSelect={() => selectSession(session.id)}
              onToggleCheck={() => toggleSessionChecked(session.id)}
            />
          ))
        )}
      </div>

      <CreateChatButton onClick={createNewChat} />
    </aside>
  );
};
