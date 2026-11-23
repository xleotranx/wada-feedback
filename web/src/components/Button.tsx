import type { ButtonHTMLAttributes } from 'react'
import s from './Button.module.css'

export type Variant = 'primary' | 'secondary' | 'ghost' | 'danger'

/** Class names for a button look, so router <Link>s can look like buttons too. */
export const buttonClass = (variant: Variant = 'primary', block = false) =>
  [s.btn, s[variant], block && s.block].filter(Boolean).join(' ')

interface Props extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant
  block?: boolean
  loading?: boolean
}

export function Button({ variant = 'primary', block, loading, disabled, className, children, ...rest }: Props) {
  return (
    <button
      type="button"
      className={[buttonClass(variant, block), className].filter(Boolean).join(' ')}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      {...rest}
    >
      {children}
    </button>
  )
}
