import { STATUS_LABEL, type Status } from '../api/types'
import s from './StatusBadge.module.css'

export function StatusBadge({ status }: { status: Status }) {
  return <span className={`${s.badge} ${s[status]}`}>{STATUS_LABEL[status]}</span>
}
