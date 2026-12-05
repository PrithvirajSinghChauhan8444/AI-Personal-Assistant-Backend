import React from 'react';

type ButtonVariant = 'primary' | 'secondary' | 'subtle' | 'ghost' | 'danger';
type ButtonSize = 'sm' | 'md' | 'lg';

interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  fullWidth?: boolean;
}

const VARIANT_CLASSES: Record<ButtonVariant, string> = {
  primary:
    'bg-[#1E3B2B] text-white hover:bg-[#162C20] active:bg-[#102218] shadow-[0_2px_8px_rgba(30,59,43,0.16)]',
  secondary:
    'bg-white text-[#18231C] hover:bg-[#F3F6F2] shadow-[0_1px_4px_rgba(24,35,28,0.05)]',
  subtle:
    'bg-[#E6EDE6] text-[#1E3B2B] hover:bg-[#DCE6DC] active:bg-[#CFDCCF]',
  ghost:
    'bg-transparent text-[#4E5B53] hover:bg-[#E6EDE6]/70 hover:text-[#18231C]',
  danger:
    'bg-[#FBECEC] text-[#A63A3A] hover:bg-[#F6DFDF]',
};

const SIZE_CLASSES: Record<ButtonSize, string> = {
  sm: 'h-8 px-3 text-xs rounded-lg gap-1.5',
  md: 'h-9 px-3.5 text-sm rounded-xl gap-2',
  lg: 'h-11 px-5 text-sm rounded-full gap-2',
};

export const Button: React.FC<ButtonProps> = ({
  variant = 'secondary',
  size = 'md',
  fullWidth = false,
  className = '',
  children,
  ...rest
}) => {
  return (
    <button
      type={rest.type ?? 'button'}
      className={`inline-flex items-center justify-center font-medium transition-all duration-150 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-45 disabled:active:scale-100 cursor-pointer ${VARIANT_CLASSES[variant]} ${SIZE_CLASSES[size]} ${fullWidth ? 'w-full' : ''} ${className}`}
      {...rest}
    >
      {children}
    </button>
  );
};
