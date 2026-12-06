import type { ReactNode } from 'react'
import s from './EmptyState.module.css'

export function EmptyState({
  icon,
  title,
  body,
  action,
}: {
  icon?: ReactNode
  title: string
  body?: string
  action?: ReactNode
}) {
  return (
    <div className={s.empty}>
      {icon && (
        <div className={s.iconWrap} aria-hidden="true">
          {icon}
        </div>
      )}
      <h2 className={s.title}>{title}</h2>
      {body && <p className={`${s.body} small`}>{body}</p>}
      {action && <div className={s.action}>{action}</div>}
    </div>
  )
}
