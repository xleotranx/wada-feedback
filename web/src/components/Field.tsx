import { useId, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes } from 'react'
import s from './Field.module.css'

interface FieldProps { label?: ReactNode; hint?: ReactNode; error?: string; counter?: boolean }

function FieldWrap({ id, label, hint, error, count, max, children }: FieldProps & { id: string; count?: number; max?: number; children: ReactNode }) {
  const metaId = id + '-meta'
  const showCount = count !== undefined && max !== undefined && count > max * 0.8
  return (
    <div className={s.field}>
      {label && <label className={s.label} htmlFor={id}>{label}</label>}
      {children}
      {(hint || error || showCount) && (
        <div className={s.meta} id={metaId}>
          {error ? <span className="error-text" role="alert">{error}</span> : <span>{hint}</span>}
          {showCount && <span aria-live="polite">{count} / {max}</span>}
        </div>
      )}
    </div>
  )
}

function fieldControlProps(id: string, { hint, error, counter, value, maxLength, className }: FieldProps & { value?: unknown; maxLength?: number; className?: string }) {
  const count = counter ? String(value ?? '').length : undefined
  const showCount = count !== undefined && maxLength !== undefined && count > maxLength * 0.8
  const hasMeta = Boolean(hint || error || showCount)
  return {
    count,
    ctrl: { id, className: [s.control, error && s.invalid, className].filter(Boolean).join(' '), 'aria-invalid': error ? true as const : undefined, 'aria-describedby': hasMeta ? id + '-meta' : undefined },
  }
}

export function Input({ label, hint, error, counter, className, ...rest }: FieldProps & InputHTMLAttributes<HTMLInputElement>) {
  const id = useId(), { count, ctrl } = fieldControlProps(id, { hint, error, counter, value: rest.value, maxLength: rest.maxLength, className })
  return <FieldWrap id={id} label={label} hint={hint} error={error} count={count} max={rest.maxLength}><input {...ctrl} {...rest} /></FieldWrap>
}

export function Textarea({ label, hint, error, counter, className, ...rest }: FieldProps & TextareaHTMLAttributes<HTMLTextAreaElement>) {
  const id = useId(), { count, ctrl } = fieldControlProps(id, { hint, error, counter, value: rest.value, maxLength: rest.maxLength, className })
  return <FieldWrap id={id} label={label} hint={hint} error={error} count={count} max={rest.maxLength}><textarea {...ctrl} {...rest} /></FieldWrap>
}

export const fieldClass = s.control
