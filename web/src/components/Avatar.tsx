import s from './Avatar.module.css'

function initials(name: string): string {
  const clean = name.trim()
  if (!clean) return '?'
  const parts = clean.split(/[\s._-]+/).filter(Boolean)
  if (parts.length >= 2) {
    return (parts[0]![0]! + parts[1]![0]!).toUpperCase()
  }
  return clean.slice(0, 2).toUpperCase()
}

export function Avatar({
  name,
  size = 'sm',
  isAdmin = false,
}: {
  name: string
  size?: 'sm' | 'md'
  isAdmin?: boolean
}) {
  return (
    <span
      className={[s.avatar, s[size], isAdmin && s.admin].filter(Boolean).join(' ')}
      aria-hidden="true"
    >
      {initials(name)}
    </span>
  )
}
