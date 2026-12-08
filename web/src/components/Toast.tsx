import { useCallback, useEffect, useState } from 'react'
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
  const t = useT(), [items, setItems] = useState<Item[]>([])
  useEffect(() => {
    const add = (item: Item) => setItems((prev) => [...prev, item].slice(-3))
    listeners.add(add)
    return () => { listeners.delete(add) }
  }, [])
  const dismiss = useCallback((id: number) => setItems((prev) => prev.filter((item) => item.id !== id)), [])
  if (items.length === 0) return null
  return (
    <div className={s.stack}>
      {items.map((item) => <ToastItem key={item.id} item={item} onDismiss={dismiss} label={t('toast.dismiss')} />)}
    </div>
  )
}

function ToastItem({ item, onDismiss, label }: { item: Item; onDismiss: (id: number) => void; label: string }) {
  useEffect(() => {
    if (item.kind === 'error') return
    const id = setTimeout(() => onDismiss(item.id), 4000)
    return () => clearTimeout(id)
  }, [item, onDismiss])
  return (
    <div role={item.kind === 'error' ? 'alert' : 'status'} className={`${s.toast} ${item.kind === 'error' ? s.error : ''}`}>
      {item.kind === 'info' ? <CheckIcon size={14} className={s.icon} /> : <span className={s.dot} aria-hidden="true" />}
      <span className={s.text}>{item.text}</span>
      <button type="button" className={s.close} onClick={() => onDismiss(item.id)} aria-label={label}><XIcon size={12} /></button>
    </div>
  )
}
