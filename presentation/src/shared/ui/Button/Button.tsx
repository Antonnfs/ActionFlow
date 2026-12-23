import { classNames } from '@shared/lib';
import type { ButtonHTMLAttributes } from 'react';

import cls from './Button.module.scss';

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  theme?: 'signal' | 'outline' | 'quiet';
}

export const Button = ({ theme = 'outline', className, type = 'button', ...rest }: ButtonProps) => (
  <button type={type} className={classNames(cls.button, cls[theme], className)} {...rest} />
);
