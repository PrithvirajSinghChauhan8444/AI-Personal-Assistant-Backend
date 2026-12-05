import React from 'react';
import { ShieldCheck } from 'lucide-react';
import { useWorkspace } from '../../state/WorkspaceContext';

interface UserPillProps {
  compact?: boolean;
}

export const UserPill: React.FC<UserPillProps> = ({ compact = false }) => {
  const { config, setConfigTab, setActiveRoute, historyMode, setHistoryMode } =
    useWorkspace();

  const initials = config.userName
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('');

  const safetyLabel =
    config.safetyMode === 'supervised'
      ? 'Supervised'
      : config.safetyMode === 'read_only'
      ? 'Read-Only'
      : 'Auto-Safe';

  const handleOpenConfig = () => {
    if (historyMode === 'expanded') {
      setHistoryMode('compact');
    }
    setConfigTab('safety');
    setActiveRoute('config');
  };

  if (compact) {
    return (
      <button
        type="button"
        onClick={handleOpenConfig}
        title={`${config.userName} · ${safetyLabel}`}
        aria-label={`${config.userName} (${safetyLabel})`}
        className="relative inline-flex h-9 w-9 items-center justify-center rounded-full bg-white text-xs font-semibold text-[#18231C] shadow-[0_2px_8px_rgba(24,35,28,0.06)] cursor-pointer"
      >
        <span className="flex h-7 w-7 items-center justify-center rounded-full bg-[#D8EAD9] text-[11px] font-bold text-[#1E3B2B]">
          {initials || 'ME'}
        </span>
        <span
          className="absolute right-0.5 bottom-0.5 h-2.5 w-2.5 rounded-full border-2 border-white bg-[#2E7D32]"
          aria-hidden="true"
        />
      </button>
    );
  }

  return (
    <button
      type="button"
      onClick={handleOpenConfig}
      title={`${config.userName} · ${safetyLabel}`}
      className="group inline-flex items-center gap-2.5 rounded-full bg-white/90 py-1 pr-3 pl-1 backdrop-blur-md shadow-[0_2px_10px_rgba(24,35,28,0.05)] transition-all hover:bg-white cursor-pointer"
    >
      <div className="relative flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[#D8EAD9] text-[11px] font-bold text-[#1E3B2B]">
        {initials || 'ME'}
        <span
          className="absolute right-0 bottom-0 h-2 w-2 rounded-full border-[1.5px] border-white bg-[#2E7D32]"
          aria-hidden="true"
        />
      </div>

      <div className="text-left">
        <div className="text-[12.5px] font-semibold leading-tight text-[#18231C]">
          {config.userName}
        </div>
        <div className="text-[10.5px] leading-tight text-[#6E7B73]">
          {config.useLocalOllama ? 'Local Private' : config.userHandle}
        </div>
      </div>

      <span className="inline-flex items-center gap-1 rounded-full bg-[#E6EFE6] px-2 py-0.5 text-[10px] font-semibold text-[#1E3B2B] transition-colors group-hover:bg-[#D8EAD9]">
        <ShieldCheck className="h-3 w-3 text-[#2F5E44]" aria-hidden="true" />
        {safetyLabel}
      </span>
    </button>
  );
};
