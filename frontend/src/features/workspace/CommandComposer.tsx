import React, { useRef, useState } from 'react';
import {
  ArrowUp,
  Check,
  Mic,
  Paperclip,
  Sparkles,
  X,
} from 'lucide-react';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { HELPER_MAP, SPECIALIST_HELPERS } from '../../data/helpers';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { HelperId } from '../../types/agent';
import type { SafetyMode } from '../../types/config';
import { SeatedCompanion } from './SeatedCompanion';

const SAMPLE_ATTACHMENTS = [
  'Electric_Bill_Nov.pdf',
  'Syllabus_Deadlines.docx',
  'Downloads_Screenshot.png',
];

const SAFETY_LABELS: Record<SafetyMode, string> = {
  supervised: 'Supervised',
  read_only: 'Read-Only',
  trusted: 'Auto-Safe',
};

interface CommandComposerProps {
  compact?: boolean;
}

export const CommandComposer: React.FC<CommandComposerProps> = ({
  compact = false,
}) => {
  const {
    submitPrompt,
    selectedHelper,
    setSelectedHelper,
    config,
    setSafetyMode,
    setActiveRoute,
    setConfigTab,
  } = useWorkspace();

  const [value, setValue] = useState('');
  const [attachments, setAttachments] = useState<string[]>([]);
  const [isListening, setIsListening] = useState(false);
  const [composerFocused, setComposerFocused] = useState(false);
  const [openMenu, setOpenMenu] = useState<'attach' | 'helpers' | 'options' | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const activeHelper = HELPER_MAP[selectedHelper] ?? HELPER_MAP.auto;

  const handleSend = () => {
    if (!value.trim()) return;
    submitPrompt(value, selectedHelper, attachments);
    setValue('');
    setAttachments([]);
    setOpenMenu(null);
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      handleSend();
    }
  };

  const handlePickFiles = (e: React.ChangeEvent<HTMLInputElement>) => {
    const files = e.target.files;
    if (!files) return;
    const names = Array.from(files).map((f) => f.name);
    setAttachments((prev) => Array.from(new Set([...prev, ...names])));
    setOpenMenu(null);
  };

  const toggleSampleAttachment = (name: string) => {
    setAttachments((prev) =>
      prev.includes(name) ? prev.filter((item) => item !== name) : [...prev, name]
    );
  };

  return (
    <div className={compact ? 'px-3 pb-3 pt-1.5' : 'px-4 pb-4 pt-2 sm:px-8 sm:pb-6'}>
      <div className={`relative mx-auto ${compact ? 'w-full' : 'max-w-[780px]'}`}>
        {/* Popover Menus (anchored above composer so never clipped) */}
        {openMenu === 'attach' && (
          <div className="me2-animate-popover absolute bottom-full left-0 z-30 mb-2 w-72 rounded-2xl border border-[#E5E8EE] bg-white p-3 shadow-[0_12px_32px_rgba(18,21,28,0.12)]">
            <div className="flex items-center justify-between pb-2 text-xs font-semibold text-[#12151C]">
              <span>Attach files for Me2</span>
              <button
                type="button"
                onClick={() => setOpenMenu(null)}
                aria-label="Close attach menu"
                className="rounded-md p-0.5 text-[#767D8A] hover:bg-[#F0F2F5] cursor-pointer"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
            <button
              type="button"
              onClick={() => fileInputRef.current?.click()}
              className="mb-2 flex w-full items-center justify-center gap-1.5 rounded-xl border border-dashed border-[#D3D8E2] bg-[#F8F9FB] px-3 py-2 text-xs font-medium text-[#12151C] hover:bg-[#F0F2F5] cursor-pointer"
            >
              <Paperclip className="h-3.5 w-3.5" aria-hidden="true" />
              Choose from computer
            </button>
            <div className="text-[11px] font-medium text-[#767D8A] mb-1.5">
              Or try a sample file
            </div>
            <div className="space-y-1">
              {SAMPLE_ATTACHMENTS.map((file) => {
                const picked = attachments.includes(file);
                return (
                  <button
                    key={file}
                    type="button"
                    onClick={() => toggleSampleAttachment(file)}
                    className="flex w-full items-center justify-between rounded-lg px-2.5 py-1.5 text-left text-xs text-[#12151C] hover:bg-[#F8F9FB] cursor-pointer"
                  >
                    <span className="truncate">{file}</span>
                    {picked && <Check className="h-3.5 w-3.5 text-[#116B45]" />}
                  </button>
                );
              })}
            </div>
          </div>
        )}

        {openMenu === 'helpers' && (
          <div className="me2-animate-popover absolute bottom-full left-12 z-30 mb-2 w-80 rounded-2xl border border-[#E5E8EE] bg-white p-2.5 shadow-[0_12px_32px_rgba(18,21,28,0.12)]">
            <div className="flex items-center justify-between px-2 pb-2 text-xs font-semibold text-[#12151C]">
              <span>Choose who handles this</span>
              <button
                type="button"
                onClick={() => setOpenMenu(null)}
                aria-label="Close helper selector"
                className="rounded-md p-0.5 text-[#767D8A] hover:bg-[#F0F2F5] cursor-pointer"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
            <div className="max-h-64 space-y-1 overflow-y-auto me2-scroll">
              {SPECIALIST_HELPERS.map((helper) => {
                const active = selectedHelper === helper.id;
                return (
                  <button
                    key={helper.id}
                    type="button"
                    onClick={() => {
                      setSelectedHelper(helper.id as HelperId);
                      setOpenMenu(null);
                    }}
                    className={`group flex w-full items-start gap-2.5 rounded-xl px-2.5 py-2 text-left transition-colors cursor-pointer ${
                      active ? 'bg-[#F0F2F5]' : 'hover:bg-[#F8F9FB]'
                    }`}
                  >
                    <HelperAvatar helperId={helper.id} size="sm" animated={active} />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center justify-between">
                        <span className="text-xs font-semibold text-[#12151C]">
                          {helper.name}
                        </span>
                        {active && (
                          <Check className="h-3.5 w-3.5 text-[#12151C]" />
                        )}
                      </div>
                      <p className="truncate text-[11px] text-[#767D8A]">
                        {helper.tagline}
                      </p>
                    </div>
                  </button>
                );
              })}
            </div>
          </div>
        )}

        {openMenu === 'options' && (
          <div className="me2-animate-popover absolute bottom-full left-28 z-30 mb-2 w-72 rounded-2xl border border-[#E5E8EE] bg-white p-3 shadow-[0_12px_32px_rgba(18,21,28,0.12)]">
            <div className="flex items-center justify-between pb-2 text-xs font-semibold text-[#12151C]">
              <span>Safety & execution mode</span>
              <button
                type="button"
                onClick={() => setOpenMenu(null)}
                aria-label="Close options"
                className="rounded-md p-0.5 text-[#767D8A] hover:bg-[#F0F2F5] cursor-pointer"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
            <div className="space-y-1.5">
              {(
                [
                  {
                    id: 'supervised',
                    title: 'Supervised (Recommended)',
                    desc: 'Asks 1-click OK before sending or modifying files',
                  },
                  {
                    id: 'read_only',
                    title: 'Read-Only Preview',
                    desc: 'Only looks up info; never changes files or sends',
                  },
                  {
                    id: 'trusted',
                    title: 'Auto-Safe Routines',
                    desc: 'Runs low-risk steps without pausing',
                  },
                ] as const
              ).map((mode) => (
                <button
                  key={mode.id}
                  type="button"
                  onClick={() => {
                    setSafetyMode(mode.id);
                    setOpenMenu(null);
                  }}
                  className={`w-full rounded-xl border px-3 py-2 text-left transition-colors cursor-pointer ${
                    config.safetyMode === mode.id
                      ? 'border-[#14171F] bg-[#F8F9FB]'
                      : 'border-[#E5E8EE] hover:bg-[#F8F9FB]'
                  }`}
                >
                  <div className="text-xs font-semibold text-[#12151C]">
                    {mode.title}
                  </div>
                  <div className="text-[11px] text-[#767D8A]">{mode.desc}</div>
                </button>
              ))}
            </div>
            <button
              type="button"
              onClick={() => {
                setOpenMenu(null);
                setConfigTab('safety');
                setActiveRoute('config');
              }}
              className="mt-2.5 w-full rounded-lg py-1.5 text-center text-xs font-medium text-[#4B42B2] hover:bg-[#EEECFC] cursor-pointer"
            >
              Open full safety settings →
            </button>
          </div>
        )}

        <input
          ref={fileInputRef}
          type="file"
          multiple
          className="hidden"
          onChange={handlePickFiles}
        />

        {/* Perched Desk-Bot Companion (inspired by tomodachi_pet.jpeg) */}
        {!compact && <SeatedCompanion composerFocused={composerFocused} />}

        {/* Floating Composer Box */}
        <div
          className={`relative z-20 bg-[#F4F6F2] shadow-[0_2px_12px_rgba(24,35,28,0.025)] transition-all focus-within:bg-white focus-within:shadow-[0_6px_22px_rgba(30,59,43,0.08)] ${
            compact ? 'rounded-2xl px-3 pb-2.5 pt-2.5' : 'rounded-[24px] px-4 pb-3 pt-3.5'
          }`}
        >
          <div className="flex items-start gap-2.5">
            <Sparkles
              className="mt-1 h-4 w-4 shrink-0 text-[#2F5E44]"
              aria-hidden="true"
            />
            <textarea
              rows={1}
              value={value}
              onChange={(e) => setValue(e.target.value)}
              onFocus={() => setComposerFocused(true)}
              onBlur={() => setComposerFocused(false)}
              onKeyDown={handleKeyDown}
              placeholder="Ask Me2 to handle a daily task..."
              aria-label="Message Me2"
              className="max-h-36 min-h-[28px] w-full resize-none bg-transparent text-[14px] leading-relaxed text-[#12151C] placeholder-[#767D8A] focus:outline-none"
            />
          </div>

          {attachments.length > 0 && (
            <div className="mt-2.5 flex flex-wrap gap-1.5 pl-6">
              {attachments.map((file) => (
                <span
                  key={file}
                  className="inline-flex items-center gap-1.5 rounded-full border border-[#E5E8EE] bg-[#F8F9FB] px-2.5 py-1 text-xs text-[#12151C]"
                >
                  <span className="max-w-[160px] truncate">{file}</span>
                  <button
                    type="button"
                    onClick={() =>
                      setAttachments((prev) => prev.filter((item) => item !== file))
                    }
                    aria-label={`Remove ${file}`}
                    className="text-[#767D8A] hover:text-[#12151C] cursor-pointer"
                  >
                    <X className="h-3 w-3" />
                  </button>
                </span>
              ))}
            </div>
          )}

          <div className="mt-3 flex items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                onClick={() =>
                  setOpenMenu((prev) => (prev === 'attach' ? null : 'attach'))
                }
                className="inline-flex h-8 items-center gap-1.5 rounded-full border border-[#E5E8EE] bg-[#F8F9FB] px-2.5 sm:px-3 text-xs font-medium text-[#545B68] transition-colors hover:border-[#D3D8E2] hover:bg-[#F0F2F5] hover:text-[#12151C] cursor-pointer"
              >
                <Paperclip className="h-3.5 w-3.5" aria-hidden="true" />
                Attach
              </button>

              <button
                type="button"
                onClick={() =>
                  setOpenMenu((prev) => (prev === 'helpers' ? null : 'helpers'))
                }
                className={`group inline-flex h-8 items-center gap-1.5 rounded-full border border-transparent px-2.5 sm:px-3 text-xs font-semibold transition-all hover:brightness-95 cursor-pointer ${activeHelper.accentBg} ${activeHelper.accentText}`}
              >
                <HelperAvatar
                  helperId={selectedHelper}
                  size="xs"
                  motion={composerFocused || openMenu === 'helpers' ? 'active' : 'static'}
                />
                <span>{activeHelper.shortLabel}</span>
              </button>

              <button
                type="button"
                onClick={() =>
                  setOpenMenu((prev) => (prev === 'options' ? null : 'options'))
                }
                className="inline-flex h-8 items-center gap-1.5 rounded-full border border-[#E5E8EE] bg-[#F8F9FB] px-2.5 sm:px-3 text-xs font-medium text-[#545B68] transition-colors hover:border-[#D3D8E2] hover:bg-[#F0F2F5] hover:text-[#12151C] cursor-pointer"
              >
                <img
                  src="/icons/shield-approval.png"
                  alt=""
                  aria-hidden="true"
                  className="h-4 w-4 object-contain"
                />
                <span>{SAFETY_LABELS[config.safetyMode]}</span>
              </button>
            </div>

            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setIsListening((prev) => !prev)}
                aria-label={isListening ? 'Stop voice input' : 'Start voice input'}
                title={isListening ? 'Listening (mock)... click to stop' : 'Voice input'}
                className={`inline-flex h-9 w-9 items-center justify-center rounded-full border transition-colors cursor-pointer ${
                  isListening
                    ? 'border-[#F6CCCA] bg-[#FDECEB] text-[#A62626]'
                    : 'border-[#E5E8EE] bg-[#F8F9FB] text-[#545B68] hover:bg-[#F0F2F5] hover:text-[#12151C]'
                }`}
              >
                <Mic className="h-4 w-4" />
              </button>

              <button
                type="button"
                onClick={handleSend}
                disabled={!value.trim()}
                aria-label="Send message"
                className="inline-flex h-9 w-9 items-center justify-center rounded-full bg-[#1E3B2B] text-white shadow-[0_2px_8px_rgba(30,59,43,0.18)] transition-all duration-150 hover:bg-[#162C20] active:scale-95 disabled:cursor-not-allowed disabled:opacity-35 disabled:active:scale-100 cursor-pointer"
              >
                <ArrowUp className="h-4 w-4" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
