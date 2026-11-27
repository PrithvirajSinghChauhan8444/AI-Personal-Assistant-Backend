import React from 'react';
import { HELPER_MAP } from '../../data/helpers';
import type { HelperId } from '../../types/agent';

interface HelperAvatarProps {
  helperId: HelperId;
  size?: 'xs' | 'sm' | 'md';
  showLabel?: boolean;
}

const HELPER_ICON_SRC: Record<HelperId, string> = {
  auto: '/icons/helper-auto.png',
  productivity: '/icons/helper-productivity.png',
  research: '/icons/helper-research.png',
  browser: '/icons/helper-browser.png',
  system: '/icons/helper-system.png',
  memory: '/icons/helper-memory.png',
  curiosity: '/icons/helper-curiosity.png',
  summarizer: '/icons/helper-summarizer.png',
};

const SIZE_MAP = {
  xs: { box: 'h-5 w-5', img: 'h-3.5 w-3.5' },
  sm: { box: 'h-6 w-6', img: 'h-4.5 w-4.5' },
  md: { box: 'h-9 w-9', img: 'h-6.5 w-6.5' },
};

export const HelperAvatar: React.FC<HelperAvatarProps> = ({
  helperId,
  size = 'sm',
  showLabel = false,
}) => {
  const helper = HELPER_MAP[helperId] ?? HELPER_MAP.auto;
  const iconSrc = HELPER_ICON_SRC[helperId] ?? HELPER_ICON_SRC.auto;
  const dims = SIZE_MAP[size];

  if (showLabel) {
    return (
      <span
        className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-0.5 text-xs font-medium ${helper.accentBg} ${helper.accentText}`}
      >
        <img
          src={iconSrc}
          alt=""
          aria-hidden="true"
          className="h-3.5 w-3.5 shrink-0 object-contain"
        />
        {helper.name}
      </span>
    );
  }

  return (
    <span
      title={`${helper.name} (${helper.handle})`}
      className={`inline-flex items-center justify-center rounded-full border border-white shadow-[0_1px_2px_rgba(18,21,28,0.08)] ${dims.box} ${helper.accentBg}`}
    >
      <img
        src={iconSrc}
        alt=""
        aria-hidden="true"
        className={`${dims.img} object-contain`}
      />
    </span>
  );
};
