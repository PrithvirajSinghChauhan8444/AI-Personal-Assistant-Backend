import React, { useId } from 'react';

interface WeatherIllustrationProps {
  className?: string;
}

/**
 * A small San Francisco weather postcard: sun breaking through a soft cloud
 * bank over the bay, with the Golden Gate silhouette tucked into the hills.
 */
export const WeatherIllustration: React.FC<WeatherIllustrationProps> = ({
  className = '',
}) => {
  const id = useId().replace(/:/g, '');

  return (
    <svg
      viewBox="0 0 280 108"
      preserveAspectRatio="xMidYMid slice"
      className={className}
      aria-hidden="true"
      focusable="false"
    >
      <defs>
        <linearGradient id={`${id}-sky`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#DCE9DD" />
          <stop offset="55%" stopColor="#EEF2E4" />
          <stop offset="100%" stopColor="#F7F0E0" />
        </linearGradient>
        <radialGradient id={`${id}-sun`} cx="38%" cy="34%" r="68%">
          <stop offset="0%" stopColor="#FBEBC5" />
          <stop offset="52%" stopColor="#F3D392" />
          <stop offset="100%" stopColor="#E3B665" />
        </radialGradient>
        <linearGradient id={`${id}-cloud`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#FFFFFF" />
          <stop offset="100%" stopColor="#E7EFE4" />
        </linearGradient>
        <linearGradient id={`${id}-hill-back`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#D5E2D0" />
          <stop offset="100%" stopColor="#C7D8C3" />
        </linearGradient>
        <linearGradient id={`${id}-hill-front`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#BDD1B8" />
          <stop offset="100%" stopColor="#A9C1A5" />
        </linearGradient>
      </defs>

      <rect width="280" height="108" fill={`url(#${id}-sky)`} />

      <circle cx="193" cy="41" r="36" fill="#F4D79A" opacity="0.18" />
      <circle cx="193" cy="41" r="27" fill="#F4D79A" opacity="0.12" />

      <g
        stroke="#DDBB78"
        strokeWidth="1.7"
        strokeLinecap="round"
        opacity="0.72"
      >
        <path d="M193 7v7" />
        <path d="M193 68v7" />
        <path d="M159 41h7" />
        <path d="M220 41h7" />
        <path d="M169 17l5 5" />
        <path d="M212 60l5 5" />
        <path d="M217 17l-5 5" />
        <path d="M174 60l-5 5" />
      </g>
      <circle cx="193" cy="41" r="21" fill={`url(#${id}-sun)`} />

      <g fill="#FFFFFF" opacity="0.82">
        <ellipse cx="177" cy="48" rx="19" ry="6.5" />
        <ellipse cx="190" cy="45" rx="13" ry="5.5" />
        <ellipse cx="165" cy="50" rx="11" ry="5" />
      </g>

      <ellipse cx="99" cy="76" rx="42" ry="7" fill="#C9D9C5" opacity="0.34" />
      <path
        d="M55 69c0-8 7-14 16-14 4-10 13-16 23-16 12 0 22 8 24 19 9 1 16 6 16 12 0 7-6 11-15 11H70c-9 0-15-4-15-12Z"
        fill={`url(#${id}-cloud)`}
      />
      <path
        d="M55 69c0 8 6 12 15 12h49c9 0 15-4 15-11-2 4-7 6-14 6H70c-7 0-13-2-15-7Z"
        fill="#DCE8D9"
        opacity="0.7"
      />

      <path
        d="M0 88c38-8 67-2 99 2 33 4 61-3 91-2 33 1 59-2 90-7v27H0Z"
        fill={`url(#${id}-hill-back)`}
        opacity="0.9"
      />

      <g
        stroke="#7F9A81"
        strokeWidth="1.2"
        strokeLinecap="round"
        fill="none"
        opacity="0.72"
      >
        <path d="M19 94h61" />
        <path d="M34 94V81M55 94V78" />
        <path d="M34 81c7 5 14 8 21 13M55 78c-8 6-20 12-36 16" />
        <path d="M30 84h8M51 81h8" />
      </g>

      <path
        d="M0 98c30-6 57-1 88 2 34 3 65-3 97-2 33 1 61-1 95-5v15H0Z"
        fill={`url(#${id}-hill-front)`}
      />

      <ellipse cx="88" cy="100" rx="82" ry="6" fill="#F8F5EA" opacity="0.5" />
      <ellipse cx="194" cy="104" rx="76" ry="5" fill="#F8F5EA" opacity="0.36" />

      <g
        stroke="#6F8873"
        strokeWidth="1.2"
        strokeLinecap="round"
        fill="none"
        opacity="0.62"
      >
        <path d="M67 29c2.5-3 5-3 7.5 0 2.5-3 5-3 7.5 0" />
        <path d="M87 23c1.8-2.2 3.6-2.2 5.4 0 1.8-2.2 3.6-2.2 5.4 0" />
      </g>
    </svg>
  );
};
