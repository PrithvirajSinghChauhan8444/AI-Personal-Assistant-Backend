import React from 'react';
import { HELPER_MAP } from '../../data/helpers';
import { useWorkspace } from '../../state/WorkspaceContext';
import { HelperAvatar } from '../../components/ui/HelperAvatar';

export const SeatedCompanion: React.FC = () => {
  const {
    config,
    selectedHelper,
    pendingApprovalCount,
    setActiveRoute,
    setConfigTab,
  } = useWorkspace();

  const { agentAppearance } = config;
  if (!agentAppearance.showSeatedCompanion) return null;

  const targetHelperId = agentAppearance.followActiveHelper
    ? selectedHelper
    : 'auto';
  const helper = HELPER_MAP[targetHelperId] ?? HELPER_MAP.auto;
  const customName =
    agentAppearance.perHelper[targetHelperId]?.customName?.trim() ||
    helper.name;

  const activePack =
    agentAppearance.perHelper[targetHelperId]?.pack ??
    agentAppearance.globalPack;

  const perchedSrc =
    activePack === 'spirit_totems'
      ? '/icons/totem-perched.png'
      : activePack === 'desk_bots'
        ? '/icons/bot-perched.png'
        : null;

  return (
    <div className="pointer-events-none flex items-end justify-end pr-4 sm:pr-6 -mb-3 relative z-10">
      <div className="pointer-events-auto flex items-center gap-2">
        {pendingApprovalCount > 0 ? (
          <button
            type="button"
            onClick={() => setActiveRoute('approvals')}
            className="rounded-full border border-[#F0CE89] bg-[#FFFDF7] px-2.5 py-1 text-[11px] font-medium text-[#9A5D07] shadow-xs transition-colors hover:bg-[#FEF3DC] cursor-pointer"
          >
            {pendingApprovalCount} waiting for OK
          </button>
        ) : (
          <button
            type="button"
            onClick={() => {
              setConfigTab('avatars');
              setActiveRoute('config');
            }}
            title="Customize agent avatars"
            className="hidden sm:inline-flex items-center gap-1.5 rounded-full border border-[#E5E8EE] bg-white/95 px-2.5 py-1 text-[11px] font-medium text-[#545B68] shadow-xs transition-colors hover:border-[#CFD5E0] hover:text-[#12151C] cursor-pointer"
          >
            <HelperAvatar helperId={targetHelperId} size="xs" />
            <span>{customName}</span>
          </button>
        )}

        <button
          type="button"
          onClick={() => {
            setConfigTab('avatars');
            setActiveRoute('config');
          }}
          title={`${customName} — click to customize agent appearance`}
          aria-label={`Customize ${customName} avatar`}
          className="group transition-transform duration-200 hover:-translate-y-0.5 cursor-pointer"
        >
          {perchedSrc ? (
            <img
              src={perchedSrc}
              alt=""
              aria-hidden="true"
              className="h-14 w-14 object-contain drop-shadow-[0_4px_8px_rgba(18,21,28,0.12)] sm:h-16 sm:w-16"
            />
          ) : (
            <div className="mb-3 rounded-2xl border border-[#E5E8EE] bg-white p-1.5 shadow-sm">
              <HelperAvatar helperId={targetHelperId} size="md" />
            </div>
          )}
        </button>
      </div>
    </div>
  );
};
