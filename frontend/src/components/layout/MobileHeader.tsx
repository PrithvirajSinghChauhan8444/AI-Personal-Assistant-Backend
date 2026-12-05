import React from 'react';
import { Menu } from 'lucide-react';
import { Me2Emblem } from '../ui/Me2Emblem';
import { useWorkspace } from '../../state/WorkspaceContext';
import { UserPill } from './UserPill';

export const MobileHeader: React.FC = () => {
  const { setMobileNavOpen, pendingApprovalCount } = useWorkspace();

  return (
    <header className="flex items-center justify-between border-b border-[#E1E4F2] bg-white/85 px-4 py-2.5 backdrop-blur-md lg:hidden">
      <button
        type="button"
        onClick={() => setMobileNavOpen(true)}
        aria-label="Open navigation menu"
        className="relative inline-flex h-9 w-9 items-center justify-center rounded-xl border border-[#C5CAE9] bg-[#E8EAF6]/70 text-[#1A237E] cursor-pointer"
      >
        <Menu className="h-4.5 w-4.5" />
        {pendingApprovalCount > 0 && (
          <span className="absolute -top-1 -right-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-[#3F51B5] px-1 text-[10px] font-semibold text-white shadow-sm">
            {pendingApprovalCount}
          </span>
        )}
      </button>

      <div className="flex items-center gap-2">
        <Me2Emblem variant="mark" className="h-6 w-6" />
        <span className="text-base font-bold tracking-tight text-[#1A237E]">
          Me2
        </span>
      </div>

      <UserPill compact />
    </header>
  );
};
