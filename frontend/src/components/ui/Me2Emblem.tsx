import React, { useId } from 'react';

interface Me2EmblemProps {
  variant?: 'mark' | 'hero';
  className?: string;
}

export const Me2Emblem: React.FC<Me2EmblemProps> = ({
  variant = 'mark',
  className = '',
}) => {
  const gradId = useId();

  if (variant === 'mark') {
    return (
      <svg
        viewBox="0 0 28 28"
        fill="none"
        aria-hidden="true"
        className={className || 'h-7 w-7'}
      >
        <circle cx="14" cy="14" r="12" fill="#14171F" />
        <path
          d="M14 5.5C14.7 10.6 17.4 13.3 22.5 14C17.4 14.7 14.7 17.4 14 22.5C13.3 17.4 10.6 14.7 5.5 14C10.6 13.3 13.3 10.6 14 5.5Z"
          fill="#FFFFFF"
        />
        <circle cx="14" cy="14" r="1.8" fill="#14171F" />
      </svg>
    );
  }

  return (
    <svg
      viewBox="0 0 96 96"
      fill="none"
      aria-hidden="true"
      className={className || 'h-20 w-20'}
    >
      <defs>
        <radialGradient id={`${gradId}-glow`} cx="50%" cy="50%" r="50%">
          <stop offset="0%" stopColor="#F8A16B" stopOpacity="0.95" />
          <stop offset="48%" stopColor="#9A93EC" stopOpacity="0.78" />
          <stop offset="100%" stopColor="#D6D3E6" stopOpacity="0.18" />
        </radialGradient>
        <linearGradient id={`${gradId}-facet`} x1="16" y1="16" x2="80" y2="80" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#B8B2D8" stopOpacity="0.82" />
          <stop offset="50%" stopColor="#F5A678" stopOpacity="0.9" />
          <stop offset="100%" stopColor="#8F88DE" stopOpacity="0.82" />
        </linearGradient>
      </defs>
      {/* Subtle diagonal soft petals inspired by the reference emblem */}
      <path
        d="M27 27C37 33 43 39 48 48C39 43 33 37 27 27Z"
        fill="#D8D4E6"
        opacity="0.7"
      />
      <path
        d="M69 27C63 37 57 43 48 48C53 39 59 33 69 27Z"
        fill="#D8D4E6"
        opacity="0.7"
      />
      <path
        d="M27 69C33 59 39 53 48 48C43 57 37 63 27 69Z"
        fill="#D8D4E6"
        opacity="0.7"
      />
      <path
        d="M69 69C59 63 53 57 48 48C57 53 63 59 69 69Z"
        fill="#D8D4E6"
        opacity="0.7"
      />
      {/* Main 4-point faceted star */}
      <path
        d="M48 8C51.6 33 63 44.4 88 48C63 51.6 51.6 63 48 88C44.4 63 33 51.6 8 48C33 44.4 44.4 33 48 8Z"
        fill={`url(#${gradId}-glow)`}
      />
      <path
        d="M48 16C50.7 35 61 45.3 80 48C61 50.7 50.7 61 48 80C45.3 61 35 50.7 16 48C35 45.3 45.3 35 48 16Z"
        fill={`url(#${gradId}-facet)`}
        opacity="0.75"
      />
      {/* Crisp center core */}
      <path
        d="M48 35C49.5 43.2 52.8 46.5 61 48C52.8 49.5 49.5 52.8 48 61C46.5 52.8 43.2 49.5 35 48C43.2 46.5 46.5 43.2 48 35Z"
        fill="#FFF5EE"
      />
    </svg>
  );
};
