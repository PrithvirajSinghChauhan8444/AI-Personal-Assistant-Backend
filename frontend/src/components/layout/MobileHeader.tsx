import React from 'react';
import { History, Menu } from 'lucide-react';
import { Me2Emblem } from '../ui/Me2Emblem';
import { useWorkspace } from '../../state/WorkspaceContext';

export const MobileHeader: React.FC = () => {
  const { setMobileNavOpen, setMobileHistoryOpen, pendingApprovalCount } =
    useWorkspace();

  return (
    <header className="flex items-center justify-between border-b border-[#E5E8EE] bg-white px-4 py-2.5 lg:hidden">
      <button
        type="button"
        onClick={() => setMobileNavOpen(true)}
        aria-label="Open navigation menu"
        className="inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] text-[#12151C] cursor-pointer"
      >
        <Menu className="h-4.5 w-4.5" />
      </button>

      <div className="flex items-center gap-2">
        <Me2Emblem variant="mark" className="h-6 w-6" />
        <span className="text-base font-bold tracking-tight text-[#12151C]">
          Me2
        </span>
      </div>

      <button
        type="button"
        onClick={() => setMobileHistoryOpen(true)}
        aria-label="Open chat history"
        className="relative inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] text-[#12151C] cursor-pointer"
      >
        <History className="h-4.5 w-4.5" />
        {pendingApprovalCount > 0 && (
          <span className="absolute -top-1 -right-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-[#14171F] px-1 text-[10px] font-semibold text-white">
            {pendingApprovalCount}
          </span>
        )}
      </button>
    </header>
  );
};
