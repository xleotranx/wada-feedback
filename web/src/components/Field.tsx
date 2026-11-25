import { useId, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes } from 'react'
import s from './Field.module.css'

interface FieldProps {
  label?: ReactNode
  hint?: ReactNode
  error?: string
  /** Shows "12 / 120" when maxLength is set. */
  counter?: boolean
}

function Meta({ id, hint, error, count, max }: { id: string; hint?: ReactNode; error?: string; count?: number; max?: number }) {
  if (!hint && !error && count === undefined) return null
  return (
    <div className={s.meta} id={id}>
      {error ? <span className="error-text" role="alert">{error}</span> : <span>{hint}</span>}
      {count !== undefined && max !== undefined && count > max * 0.8 && (
        <span aria-live="polite">
          {count} / {max}
        </span>
      )}
    </div>
  )
}

export function Input({ label, hint, error, counter, className, ...rest }: FieldProps & InputHTMLAttributes<HTMLInputElement>) {
  const id = useId()
  const metaId = id + '-meta'
  const count = counter ? String(rest.value ?? '').length : undefined
  const showCount = count !== undefined && rest.maxLength !== undefined && count > rest.maxLength * 0.8
  const hasMeta = Boolean(hint || error || showCount)
  return (
    <div className={s.field}>
      {label && <label className={s.label} htmlFor={id}>{label}</label>}
      <input
        id={id}
        className={[s.control, error && s.invalid, className].filter(Boolean).join(' ')}
        aria-invalid={error ? true : undefined}
        aria-describedby={hasMeta ? metaId : undefined}
        {...rest}
      />
      {hasMeta && <Meta id={metaId} hint={hint} error={error} count={count} max={rest.maxLength} />}
    </div>
  )
}

export function Textarea({ label, hint, error, counter, className, ...rest }: FieldProps & TextareaHTMLAttributes<HTMLTextAreaElement>) {
  const id = useId()
  const metaId = id + '-meta'
  const count = counter ? String(rest.value ?? '').length : undefined
  const showCount = count !== undefined && rest.maxLength !== undefined && count > rest.maxLength * 0.8
  const hasMeta = Boolean(hint || error || showCount)
  return (
    <div className={s.field}>
      {label && <label className={s.label} htmlFor={id}>{label}</label>}
      <textarea
        id={id}
        className={[s.control, error && s.invalid, className].filter(Boolean).join(' ')}
        aria-invalid={error ? true : undefined}
        aria-describedby={hasMeta ? metaId : undefined}
        {...rest}
      />
      {hasMeta && <Meta id={metaId} hint={hint} error={error} count={count} max={rest.maxLength} />}
    </div>
  )
}

export const fieldClass = s.control
