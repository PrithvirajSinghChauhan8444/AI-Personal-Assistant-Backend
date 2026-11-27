import React from 'react';
import { Check, Pin, ShieldAlert } from 'lucide-react';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import type { ChatSession } from '../../types/chat';

interface CompactSessionItemProps {
  session: ChatSession;
  isActive: boolean;
  isChecked: boolean;
  onSelect: () => void;
  onToggleCheck: () => void;
}

const PREVIEW_TONE_CLASSES = {
  warm: 'from-[#F7E0D4] via-[#F2E6EE] to-[#E6E5F7]',
  cool: 'from-[#DCE7FA] via-[#ECE9FA] to-[#F4E6DF]',
  sage: 'from-[#DCEFE6] via-[#E9F1F6] to-[#EEF0F6]',
};

export const CompactSessionItem: React.FC<CompactSessionItemProps> = ({
  session,
  isActive,
  isChecked,
  onSelect,
  onToggleCheck,
}) => {
  return (
    <div
      className={`group rounded-2xl border p-3 transition-colors duration-150 ${
        isActive
          ? 'border-[#CFD5E0] bg-[#F8F9FB] shadow-[0_1px_3px_rgba(18,21,28,0.04)]'
          : 'border-transparent bg-white hover:border-[#E5E8EE] hover:bg-[#FAFBFD]'
      }`}
    >
      <div className="flex items-start gap-2.5">
        <button
          type="button"
          role="checkbox"
          aria-checked={isChecked}
          aria-label={`Select ${session.title}`}
          onClick={(e) => {
            e.stopPropagation();
            onToggleCheck();
          }}
          className={`mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px] border transition-colors cursor-pointer ${
            isChecked
              ? 'border-[#14171F] bg-[#14171F] text-white'
              : 'border-[#CFD5E0] bg-white hover:border-[#9AA3B5]'
          }`}
        >
          {isChecked && <Check className="h-3 w-3" strokeWidth={2.5} />}
        </button>

        <button
          type="button"
          onClick={onSelect}
          className="min-w-0 flex-1 text-left cursor-pointer"
        >
          <div className="flex items-center justify-between gap-1.5">
            <span className="truncate text-[13.5px] font-semibold text-[#12151C]">
              {session.title}
            </span>
            {session.pinned && (
              <Pin className="h-3 w-3 shrink-0 text-[#767D8A]" aria-hidden="true" />
            )}
          </div>

          <p className="mt-0.5 line-clamp-1 text-[12px] text-[#545B68]">
            {session.preview}
          </p>

          {session.previewCard && (
            <div
              className={`mt-2.5 rounded-xl border border-[#E5E8EE] bg-gradient-to-br ${
                PREVIEW_TONE_CLASSES[session.previewCard.tone]
              } p-2.5`}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-[11.5px] font-semibold text-[#12151C]">
                  {session.previewCard.title}
                </span>
                <span className="shrink-0 rounded-full bg-white/85 px-2 py-0.5 text-[10px] font-medium text-[#12151C]">
                  {session.previewCard.tag}
                </span>
              </div>
              <p className="mt-1 line-clamp-1 text-[11px] text-[#545B68]">
                {session.previewCard.subtitle}
              </p>
            </div>
          )}

          <div className="mt-2.5 flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5">
              <div className="flex -space-x-1.5">
                {session.helpers.slice(0, 3).map((h) => (
                  <HelperAvatar key={h} helperId={h} size="xs" />
                ))}
              </div>
              {session.status === 'needs_approval' && (
                <span className="inline-flex items-center gap-1 rounded-full bg-[#FEF3DC] px-2 py-0.5 text-[10px] font-medium text-[#9A5D07]">
                  <ShieldAlert className="h-2.5 w-2.5" aria-hidden="true" />
                  1-click OK
                </span>
              )}
            </div>
            <span className="shrink-0 text-[11px] tabular-nums text-[#767D8A]">
              {session.updatedAtLabel}
            </span>
          </div>
        </button>
      </div>
    </div>
  );
};
