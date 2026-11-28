import React from 'react';
import { HELPER_MAP } from '../../data/helpers';
import { useWorkspace } from '../../state/WorkspaceContext';
import type {
  AvatarFrameShape,
  AvatarTintId,
  HelperId,
} from '../../types/agent';

interface HelperAvatarProps {
  helperId: HelperId;
  size?: 'xs' | 'sm' | 'md' | 'lg';
  showLabel?: boolean;
}

const TOTEM_SRC: Record<HelperId, string> = {
  auto: '/icons/totem-auto.png',
  productivity: '/icons/totem-productivity.png',
  research: '/icons/totem-research.png',
  browser: '/icons/totem-browser.png',
  system: '/icons/totem-system.png',
  memory: '/icons/totem-memory.png',
  curiosity: '/icons/totem-curiosity.png',
  summarizer: '/icons/totem-summarizer.png',
};

const DESK_BOT_SRC: Record<HelperId, string> = {
  auto: '/icons/bot-auto.png',
  productivity: '/icons/bot-productivity.png',
  research: '/icons/bot-research.png',
  browser: '/icons/bot-browser.png',
  system: '/icons/bot-system.png',
  memory: '/icons/bot-memory.png',
  curiosity: '/icons/bot-curiosity.png',
  summarizer: '/icons/bot-summarizer.png',
};

const FROSTED_ICON_SRC: Record<HelperId, string> = {
  auto: '/icons/helper-auto.png',
  productivity: '/icons/helper-productivity.png',
  research: '/icons/helper-research.png',
  browser: '/icons/helper-browser.png',
  system: '/icons/helper-system.png',
  memory: '/icons/helper-memory.png',
  curiosity: '/icons/helper-curiosity.png',
  summarizer: '/icons/helper-summarizer.png',
};

const TINT_STYLES: Record<
  Exclude<AvatarTintId, 'default'>,
  { bg: string; text: string; ring: string }
> = {
  iris: { bg: 'bg-[#EEECFC]', text: 'text-[#4B42B2]', ring: 'ring-[#DBD6FA]' },
  sky: { bg: 'bg-[#E8F3FF]', text: 'text-[#1D5BA3]', ring: 'ring-[#CBE2FA]' },
  mint: { bg: 'bg-[#E6F6EE]', text: 'text-[#116B45]', ring: 'ring-[#CBEAD9]' },
  amber: { bg: 'bg-[#FEF3DC]', text: 'text-[#9A5D07]', ring: 'ring-[#F9DFAA]' },
  violet: { bg: 'bg-[#F2EFFB]', text: 'text-[#5A3EA8]', ring: 'ring-[#E2D9FA]' },
  rose: { bg: 'bg-[#FCEEF3]', text: 'text-[#9F2957]', ring: 'ring-[#F6D5E2]' },
  obsidian: {
    bg: 'bg-[#14171F]',
    text: 'text-white',
    ring: 'ring-[#2D3342]',
  },
};

const SHAPE_CLASSES: Record<AvatarFrameShape, string> = {
  circle: 'rounded-full border border-white shadow-[0_1px_2px_rgba(18,21,28,0.08)]',
  squircle:
    'rounded-xl border border-white shadow-[0_1px_2px_rgba(18,21,28,0.08)]',
  cutout: 'rounded-none border-0 bg-transparent shadow-none',
};

const SIZE_MAP = {
  xs: { box: 'h-5 w-5', img: 'h-4 w-4' },
  sm: { box: 'h-6 w-6', img: 'h-5 w-5' },
  md: { box: 'h-10 w-10', img: 'h-8 w-8' },
  lg: { box: 'h-14 w-14', img: 'h-12 w-12' },
};

export const HelperAvatar: React.FC<HelperAvatarProps> = ({
  helperId,
  size = 'sm',
  showLabel = false,
}) => {
  const { config } = useWorkspace();
  const helper = HELPER_MAP[helperId] ?? HELPER_MAP.auto;
  const appearance = config.agentAppearance;
  const override = appearance.perHelper[helperId];

  const pack = override?.pack ?? appearance.globalPack;
  const shape = override?.shape ?? appearance.globalShape;
  const tint = override?.tint ?? 'default';
  const displayName = override?.customName?.trim() || helper.name;

  const iconSrc =
    override?.customImageUrl ||
    (pack === 'spirit_totems'
      ? TOTEM_SRC[helperId]
      : pack === 'desk_bots'
        ? DESK_BOT_SRC[helperId]
        : FROSTED_ICON_SRC[helperId]) ||
    TOTEM_SRC.auto;

  const tintClasses =
    tint === 'default'
      ? {
          bg: pack === 'spirit_totems' ? 'bg-white' : helper.accentBg,
          text: helper.accentText,
          ring: '',
        }
      : TINT_STYLES[tint];

  const dims = SIZE_MAP[size];

  if (showLabel) {
    return (
      <span
        className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-0.5 text-xs font-medium ${tintClasses.bg} ${tintClasses.text}`}
      >
        <img
          src={iconSrc}
          alt=""
          aria-hidden="true"
          className="h-4 w-4 shrink-0 rounded-full object-contain"
        />
        {displayName}
      </span>
    );
  }

  return (
    <span
      title={`${displayName} (${helper.handle})`}
      className={`inline-flex shrink-0 items-center justify-center overflow-hidden ${
        dims.box
      } ${SHAPE_CLASSES[shape]} ${
        shape === 'cutout' ? '' : tintClasses.bg
      }`}
    >
      <img
        src={iconSrc}
        alt=""
        aria-hidden="true"
        className={`${
          override?.customImageUrl ? 'h-full w-full object-cover' : `${dims.img} object-contain`
        }`}
      />
    </span>
  );
};
