import React from 'react';
import type { StarterActionConfig } from '../../data/mockRoutines';

interface StarterCardProps {
  item: StarterActionConfig;
  onSelect: (item: StarterActionConfig) => void;
}

const ICON_SRC_MAP: Record<StarterActionConfig['iconName'], string> = {
  mail: '/icons/starter-inbox.png',
  folder: '/icons/starter-files.png',
  compass: '/icons/starter-research.png',
};

const CARD_SURFACE_MAP: Record<StarterActionConfig['iconName'], string> = {
  mail: 'border-[#C5CAE9] bg-[#F4F6FC] hover:border-[#7986CB] hover:bg-[#ECEFFB] hover:shadow-[0_8px_22px_rgba(63,81,181,0.12)]',
  folder: 'border-[#C5CAE9] bg-[#EEF0FA] hover:border-[#7986CB] hover:bg-[#E8EAF6] hover:shadow-[0_8px_22px_rgba(63,81,181,0.12)]',
  compass: 'border-[#C5CAE9] bg-[#F4F6FC] hover:border-[#7986CB] hover:bg-[#ECEFFB] hover:shadow-[0_8px_22px_rgba(63,81,181,0.12)]',
};

export const StarterCard: React.FC<StarterCardProps> = ({ item, onSelect }) => {
  const iconSrc = ICON_SRC_MAP[item.iconName];
  const cardSurface = CARD_SURFACE_MAP[item.iconName];

  return (
    <button
      type="button"
      onClick={() => onSelect(item)}
      className="group block h-full w-full text-left cursor-pointer"
    >
      <div
        className={`flex h-full flex-row items-start gap-3 rounded-2xl border p-3.5 shadow-[0_2px_6px_rgba(18,21,28,0.03)] transition-all duration-150 group-hover:-translate-y-0.5 group-active:translate-y-0 sm:flex-col sm:gap-0 sm:p-4 ${cardSurface}`}
      >
        <div
          className={`inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br sm:mb-3.5 sm:h-11 sm:w-11 ${item.badgeTone} shadow-[inset_0_0_0_1px_rgba(255,255,255,0.75)] transition-transform duration-150 group-hover:scale-105`}
        >
          <img
            src={iconSrc}
            alt=""
            aria-hidden="true"
            className="h-7 w-7 object-contain sm:h-8 sm:w-8"
          />
        </div>
        <div className="min-w-0">
          <h3 className="text-[14px] font-semibold leading-snug text-[#12151C]">
            {item.title}
          </h3>
          <p className="mt-0.5 line-clamp-2 text-[12.5px] leading-relaxed text-[#545B68] sm:mt-1">
            {item.description}
          </p>
        </div>
      </div>
    </button>
  );
};
