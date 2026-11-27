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
    'bg-[#14171F] text-white hover:bg-[#222836] active:bg-[#0D0F15] shadow-[0_1px_2px_rgba(18,21,28,0.16),inset_0_1px_0_rgba(255,255,255,0.12)]',
  secondary:
    'bg-white text-[#12151C] border border-[#E5E8EE] hover:bg-[#F8F9FB] hover:border-[#D3D8E2] shadow-[0_1px_2px_rgba(18,21,28,0.04)]',
  subtle:
    'bg-[#F0F2F5] text-[#12151C] hover:bg-[#E5E8EE] active:bg-[#DCE0E8]',
  ghost:
    'bg-transparent text-[#545B68] hover:bg-[#F0F2F5] hover:text-[#12151C]',
  danger:
    'bg-[#FDECEB] text-[#A62626] border border-[#F6CCCA] hover:bg-[#FADAD8]',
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
