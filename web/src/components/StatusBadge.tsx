import type { Status } from '../api/types'
import { useT } from '../i18n'
import s from './StatusBadge.module.css'

export function StatusBadge({ status }: { status: Status }) {
  const t = useT()
  return <span className={`${s.badge} ${s[status]}`}>{t(`status.${status}`)}</span>
}
