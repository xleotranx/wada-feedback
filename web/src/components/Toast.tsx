import { useEffect, useState } from 'react'
import { useT } from '../i18n'
import { CheckIcon, XIcon } from './Icons'
import s from './Toast.module.css'

type Item = { id: number; text: string; kind: 'info' | 'error' }

let nextId = 1
const listeners = new Set<(item: Item) => void>()

export const toast = {
  info: (text: string) => listeners.forEach((fn) => fn({ id: nextId++, text, kind: 'info' })),
  error: (text: string) => listeners.forEach((fn) => fn({ id: nextId++, text, kind: 'error' })),
}

export function ToastHost() {
  const t = useT()
  const [item, setItem] = useState<Item | null>(null)
  useEffect(() => {
    listeners.add(setItem)
    return () => {
      listeners.delete(setItem)
    }
  }, [])
  useEffect(() => {
    if (!item || item.kind === 'error') return
    const t = setTimeout(() => setItem(null), 4000)
    return () => clearTimeout(t)
  }, [item])
  if (!item) return null
  return (
    <div
      key={item.id}
      role={item.kind === 'error' ? 'alert' : 'status'}
      className={`${s.toast} ${item.kind === 'error' ? s.error : ''}`}
      onClick={() => setItem(null)}
    >
      {item.kind === 'info' ? <CheckIcon size={14} className={s.icon} /> : <span className={s.dot} aria-hidden="true" />}
      <span>{item.text}</span>
      {item.kind === 'error' && (
        <button type="button" className={s.close} onClick={() => setItem(null)} aria-label={t('toast.dismiss')}>
          <XIcon size={12} />
        </button>
      )}
    </div>
  )
}
