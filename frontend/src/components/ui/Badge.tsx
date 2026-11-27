import React from 'react';

type BadgeTone = 'neutral' | 'obsidian' | 'emerald' | 'amber' | 'rose' | 'iris';

interface BadgeProps {
  children: React.ReactNode;
  tone?: BadgeTone;
  className?: string;
}

const TONE_CLASSES: Record<BadgeTone, string> = {
  neutral: 'bg-[#F0F2F5] text-[#545B68] border-[#E5E8EE]',
  obsidian: 'bg-[#14171F] text-white border-[#14171F]',
  emerald: 'bg-[#E6F6EE] text-[#116B45] border-[#CBEAD9]',
  amber: 'bg-[#FEF3DC] text-[#9A5D07] border-[#F9DFAA]',
  rose: 'bg-[#FDECEB] text-[#A62626] border-[#F6CCCA]',
  iris: 'bg-[#EEECFC] text-[#4B42B2] border-[#DBD6FA]',
};

export const Badge: React.FC<BadgeProps> = ({
  children,
  tone = 'neutral',
  className = '',
}) => {
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs font-medium tabular-nums ${TONE_CLASSES[tone]} ${className}`}
    >
      {children}
    </span>
  );
};
