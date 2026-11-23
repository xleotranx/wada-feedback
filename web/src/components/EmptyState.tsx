import type { ReactNode } from 'react'
import s from './EmptyState.module.css'

export function EmptyState({ title, body, action }: { title: string; body?: string; action?: ReactNode }) {
  return (
    <div className={s.empty}>
      <p className={s.title}>{title}</p>
      {body && <p className={`${s.body} small`}>{body}</p>}
      {action && <div className={s.action}>{action}</div>}
    </div>
  )
}
