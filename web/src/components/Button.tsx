import type { ButtonHTMLAttributes } from 'react'
import s from './Button.module.css'

export type Variant = 'primary' | 'secondary' | 'ghost' | 'danger'
export type Size = 'md' | 'sm'

export const buttonClass = (variant: Variant = 'primary', block = false, size: Size = 'md', iconOnly = false) =>
  [s.btn, s[variant], size === 'sm' && s.sm, iconOnly && s.iconOnly, block && s.block].filter(Boolean).join(' ')

interface Props extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant; block?: boolean; size?: Size; iconOnly?: boolean; loading?: boolean
}

export function Button({ variant = 'primary', block, size = 'md', iconOnly = false, loading, disabled, className, children, ...rest }: Props) {
  return (
    <button type="button" className={[buttonClass(variant, block, size, iconOnly), className].filter(Boolean).join(' ')}
      disabled={disabled || loading} aria-busy={loading || undefined} {...rest}>{loading && <span className={s.spinner} aria-hidden="true" />}{children}</button>
  )
}
