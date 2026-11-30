import React from 'react';
import { HELPER_MAP } from '../../data/helpers';
import { useWorkspace } from '../../state/WorkspaceContext';
import type {
  AvatarFrameShape,
  AvatarMotionState,
  AvatarTintId,
  HelperId,
} from '../../types/agent';

interface HelperAvatarProps {
  helperId: HelperId;
  size?: 'xs' | 'sm' | 'md' | 'lg';
  showLabel?: boolean;
  /** Play animated WebP expression when Spirit Totems or Chibi Doodles is active */
  animated?: boolean;
  /** Explicit expression state ('static' | 'idle' | 'active' | 'alert') */
  motion?: AvatarMotionState;
}

const DOODLE_SRC: Record<HelperId, string> = {
  auto: '/icons/doodle-auto.png',
  productivity: '/icons/doodle-productivity.png',
  research: '/icons/doodle-research.png',
  browser: '/icons/doodle-browser.png',
  system: '/icons/doodle-system.png',
  memory: '/icons/doodle-memory.png',
  curiosity: '/icons/doodle-curiosity.png',
  summarizer: '/icons/doodle-summarizer.png',
};

const PIP_SRC: Record<HelperId, string> = {
  auto: '/mascots/pip-avatar-planner.png',
  productivity: '/mascots/pip-avatar-productivity.png',
  research: '/mascots/pip-avatar-research.png',
  browser: '/mascots/pip-avatar-browser.png',
  system: '/mascots/pip-avatar-system.png',
  memory: '/mascots/pip-avatar-memory.png',
  curiosity: '/mascots/pip-avatar-curiosity.png',
  summarizer: '/mascots/pip-avatar-summarizer.png',
};

const DOODLE_IDLE_SRC: Record<HelperId, string> = {
  auto: '/icons/doodle-auto-idle.webp',
  productivity: '/icons/doodle-productivity-idle.webp',
  research: '/icons/doodle-research-idle.webp',
  browser: '/icons/doodle-browser-idle.webp',
  system: '/icons/doodle-system-idle.webp',
  memory: '/icons/doodle-memory-idle.webp',
  curiosity: '/icons/doodle-curiosity-idle.webp',
  summarizer: '/icons/doodle-summarizer-idle.webp',
};

const DOODLE_ACTIVE_SRC: Record<HelperId, string> = {
  auto: '/icons/doodle-auto-active.webp',
  productivity: '/icons/doodle-productivity-active.webp',
  research: '/icons/doodle-research-active.webp',
  browser: '/icons/doodle-browser-active.webp',
  system: '/icons/doodle-system-active.webp',
  memory: '/icons/doodle-memory-active.webp',
  curiosity: '/icons/doodle-curiosity-active.webp',
  summarizer: '/icons/doodle-summarizer-active.webp',
};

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

const TOTEM_ANIM_SRC: Record<HelperId, string> = {
  auto: '/icons/totem-auto-anim.webp',
  productivity: '/icons/totem-productivity-anim.webp',
  research: '/icons/totem-research-anim.webp',
  browser: '/icons/totem-browser-anim.webp',
  system: '/icons/totem-system-anim.webp',
  memory: '/icons/totem-memory-anim.webp',
  curiosity: '/icons/totem-curiosity-anim.webp',
  summarizer: '/icons/totem-summarizer-anim.webp',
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
  animated = false,
  motion,
}) => {
  const { config } = useWorkspace();
  const helper = HELPER_MAP[helperId] ?? HELPER_MAP.auto;
  const appearance = config.agentAppearance;
  const override = appearance.perHelper[helperId];

  const pack = override?.pack ?? appearance.globalPack;
  const shape = override?.shape ?? appearance.globalShape;
  const tint = override?.tint ?? 'default';
  const displayName = override?.customName?.trim() || helper.name;

  const effectiveMotion: AvatarMotionState =
    motion ?? (animated ? 'active' : 'static');

  const iconSrc =
    override?.customImageUrl ||
    (pack === 'me2_mascots'
      ? PIP_SRC[helperId]
      : pack === 'chibi_doodles'
      ? DOODLE_SRC[helperId]
      : pack === 'spirit_totems'
        ? TOTEM_SRC[helperId]
        : pack === 'desk_bots'
          ? DESK_BOT_SRC[helperId]
          : FROSTED_ICON_SRC[helperId]) ||
    DOODLE_SRC.auto;

  let animSrc: string | null = null;
  if (!override?.customImageUrl && effectiveMotion !== 'static') {
    if (pack === 'chibi_doodles') {
      animSrc =
        effectiveMotion === 'active' || effectiveMotion === 'alert'
          ? DOODLE_ACTIVE_SRC[helperId] ?? DOODLE_ACTIVE_SRC.auto
          : DOODLE_IDLE_SRC[helperId] ?? DOODLE_IDLE_SRC.auto;
    } else if (pack === 'spirit_totems') {
      animSrc = TOTEM_ANIM_SRC[helperId] ?? TOTEM_ANIM_SRC.auto;
    }
  }

  const tintClasses =
    tint === 'default'
      ? {
          bg:
            pack === 'me2_mascots' || pack === 'chibi_doodles' || pack === 'spirit_totems'
              ? 'bg-white'
              : helper.accentBg,
          text: helper.accentText,
          ring: '',
        }
      : TINT_STYLES[tint];

  const dims = SIZE_MAP[size];

  const renderGraphic = (imgClass: string) => {
    const graphicClass = `${imgClass}${
      pack === 'me2_mascots' && effectiveMotion !== 'static'
        ? ` me2-pip-motion-${effectiveMotion}`
        : ''
    }`;

    return animSrc ? (
      <picture className="contents">
        <source srcSet={iconSrc} media="(prefers-reduced-motion: reduce)" />
        <img src={animSrc} alt="" aria-hidden="true" className={graphicClass} />
      </picture>
    ) : (
      <img src={iconSrc} alt="" aria-hidden="true" className={graphicClass} />
    );
  };

  if (showLabel) {
    return (
      <span
        className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-0.5 text-xs font-medium ${tintClasses.bg} ${tintClasses.text}`}
      >
        {renderGraphic('me2-avatar-hover h-4 w-4 shrink-0 rounded-full object-contain')}
        {displayName}
      </span>
    );
  }

  return (
    <span
      title={`${displayName} (${helper.handle})`}
      className={`me2-avatar-hover inline-flex shrink-0 items-center justify-center overflow-hidden ${
        dims.box
      } ${SHAPE_CLASSES[shape]} ${
        shape === 'cutout' ? '' : tintClasses.bg
      }`}
    >
      {renderGraphic(
        override?.customImageUrl
          ? 'h-full w-full object-cover'
          : `${dims.img} object-contain`,
      )}
    </span>
  );
};
