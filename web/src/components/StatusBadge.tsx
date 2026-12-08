import { isStatusKind, type Status, type StatusKind } from '../api/types'
import { statusText } from '../i18n'
import s from './StatusBadge.module.css'

export function StatusBadge({ status, name, kind }: { status: Status; name?: string; kind?: StatusKind }) {
  const stage = kind ?? (isStatusKind(status) ? status : 'open')
  const label = statusText(name, stage)
  return <span className={`${s.badge} ${s[stage]}`} title={label}><span className={s.text}>{label}</span></span>
}
