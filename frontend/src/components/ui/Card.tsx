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
      className={`rounded-2xl border border-[#E5E8EE] bg-white ${
        interactive
          ? 'transition-all duration-150 hover:border-[#CFD5E0] hover:shadow-[0_6px_18px_rgba(18,21,28,0.05)]'
          : 'shadow-[0_1px_2px_rgba(18,21,28,0.03)]'
      } ${PADDING_MAP[padding]} ${className}`}
      {...rest}
    >
      {children}
    </div>
  );
};
