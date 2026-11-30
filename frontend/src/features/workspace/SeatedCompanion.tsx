import React, { useState } from 'react';
import { HELPER_MAP } from '../../data/helpers';
import { useWorkspace } from '../../state/WorkspaceContext';
import { HelperAvatar } from '../../components/ui/HelperAvatar';

const PIP_COMPANION_SRC: Record<string, string> = {
  auto: '/mascots/pip-avatar-planner.png',
  productivity: '/mascots/pip-avatar-productivity.png',
  research: '/mascots/pip-avatar-research.png',
  browser: '/mascots/pip-avatar-browser.png',
  system: '/mascots/pip-avatar-system.png',
  memory: '/mascots/pip-avatar-memory.png',
  curiosity: '/mascots/pip-avatar-curiosity.png',
  summarizer: '/mascots/pip-avatar-summarizer.png',
};

interface SeatedCompanionProps {
  composerFocused?: boolean;
}

export const SeatedCompanion: React.FC<SeatedCompanionProps> = ({
  composerFocused = false,
}) => {
  const {
    config,
    selectedHelper,
    pendingApprovalCount,
    setActiveRoute,
    setConfigTab,
  } = useWorkspace();
  const [hovered, setHovered] = useState(false);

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

  const doodlePerchedAnim =
    composerFocused || hovered
      ? '/icons/doodle-perched-active.webp'
      : '/icons/doodle-perched-idle.webp';

  const motionState =
    composerFocused || hovered
      ? 'active'
      : 'static';

  const renderCompanionGraphic = () => {
    if (activePack === 'me2_mascots') {
      return (
        <img
          src={PIP_COMPANION_SRC[targetHelperId] ?? '/mascots/pip-avatar-base.png'}
          alt=""
          aria-hidden="true"
          className={`h-[84px] w-[84px] object-contain drop-shadow-[0_5px_10px_rgba(18,21,28,0.10)] sm:h-[96px] sm:w-[96px] ${
            composerFocused || hovered ? 'me2-pip-float-active' : 'me2-pip-float'
          }`}
        />
      );
    }

    if (activePack === 'chibi_doodles') {
      if (targetHelperId === 'auto') {
        return (
          <picture className="contents">
            <source
              srcSet="/icons/doodle-perched.png"
              media="(prefers-reduced-motion: reduce)"
            />
            <img
              src={doodlePerchedAnim}
              alt=""
              aria-hidden="true"
              className="h-16 w-16 object-contain drop-shadow-[0_4px_8px_rgba(18,21,28,0.10)] transition-transform duration-200 group-hover:scale-105 sm:h-[72px] sm:w-[72px]"
            />
          </picture>
        );
      }
      return (
        <div className="mb-3 rounded-2xl border border-[#E5E8EE] bg-white p-1.5 shadow-[0_4px_12px_rgba(18,21,28,0.08)]">
          <HelperAvatar
            helperId={targetHelperId}
            size="md"
            motion={motionState}
          />
        </div>
      );
    }

    if (activePack === 'spirit_totems') {
      return (
        <picture className="contents">
          <source
            srcSet="/icons/totem-perched.png"
            media="(prefers-reduced-motion: reduce)"
          />
          <img
            src="/icons/totem-perched-anim.webp"
            alt=""
            aria-hidden="true"
            className="h-14 w-14 object-contain drop-shadow-[0_4px_8px_rgba(18,21,28,0.10)] transition-transform duration-200 group-hover:scale-105 sm:h-16 sm:w-16"
          />
        </picture>
      );
    }

    if (activePack === 'desk_bots') {
      return (
        <img
          src="/icons/bot-perched.png"
          alt=""
          aria-hidden="true"
          className="h-14 w-14 object-contain drop-shadow-[0_4px_8px_rgba(18,21,28,0.10)] transition-transform duration-200 group-hover:scale-105 sm:h-16 sm:w-16"
        />
      );
    }

    return (
      <div className="mb-3 rounded-2xl border border-[#E5E8EE] bg-white p-1.5 shadow-sm">
        <HelperAvatar helperId={targetHelperId} size="md" />
      </div>
    );
  };

  return (
    <div className="pointer-events-none flex items-end justify-end pr-4 sm:pr-6 -mb-3.5 relative z-20">
      <div className="pointer-events-auto flex items-center gap-2">
        {pendingApprovalCount > 0 ? (
          <button
            type="button"
            onClick={() => setActiveRoute('approvals')}
            className="mb-4 rounded-full border border-[#F0CE89] bg-[#FFFDF7] px-2.5 py-1 text-[11px] font-medium text-[#9A5D07] shadow-xs transition-colors hover:bg-[#FEF3DC] cursor-pointer"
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
            title="Customize Me2 mascot"
            className="mb-4 hidden sm:inline-flex items-center gap-1.5 rounded-full border border-[#E5E8EE] bg-white/95 px-2.5 py-1 text-[11px] font-medium text-[#545B68] shadow-xs transition-colors hover:border-[#CFD5E0] hover:text-[#12151C] cursor-pointer"
          >
            <HelperAvatar
              helperId={targetHelperId}
              size="xs"
              motion={composerFocused || hovered ? 'active' : 'static'}
            />
            <span>{customName}</span>
          </button>
        )}

        <button
          key={`${targetHelperId}-${activePack}`}
          type="button"
          onMouseEnter={() => setHovered(true)}
          onMouseLeave={() => setHovered(false)}
          onClick={() => {
            setConfigTab('avatars');
            setActiveRoute('config');
          }}
          title={`${customName} — click to customize Pip`}
          aria-label={`Customize ${customName}'s Pip mascot`}
          className="group me2-companion-settle transition-transform duration-200 hover:-translate-y-0.5 cursor-pointer"
        >
          {renderCompanionGraphic()}
        </button>
      </div>
    </div>
  );
};
