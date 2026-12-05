import React from 'react';

interface CardProps extends React.HTMLAttributes<HTMLDivElement> {
  interactive?: boolean;
  padding?: 'none' | 'sm' | 'md' | 'lg';
}

const PADDING_MAP = {
  none: '',
  sm: 'p-3.5',
  md: 'p-5',
  lg: 'p-6',
};

export const Card: React.FC<CardProps> = ({
  interactive = false,
  padding = 'md',
  className = '',
  children,
  ...rest
}) => {
  return (
    <div
      className={`rounded-[24px] bg-white ${
        interactive
          ? 'transition-all duration-150 hover:shadow-[0_6px_22px_rgba(15,23,42,0.042),0_1px_3px_rgba(15,23,42,0.015)]'
          : 'shadow-[0_2px_14px_rgba(15,23,42,0.024),0_1px_2px_rgba(15,23,42,0.015)]'
      } ${PADDING_MAP[padding]} ${className}`}
      {...rest}
    >
      {children}
    </div>
  );
};
