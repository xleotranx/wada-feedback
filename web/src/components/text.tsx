import type { ReactNode } from 'react'
import { getLang, t } from '../i18n'

// Auto-links http(s):// URLs in plain text. No Markdown, no HTML parsing, no XSS surface.
const URL_RE = /(https?:\/\/[^\s<>()]+[^\s<>().,!?;:'"])/g

export function Linkify({ text }: { text: string }) {
  const parts = text.split(URL_RE)
  const out: ReactNode[] = []
  for (let i = 0; i < parts.length; i++) {
    const part = parts[i]!
    if (i % 2 === 1) {
      out.push(
        <a key={i} href={part} target="_blank" rel="noopener noreferrer nofollow ugc">
          {part}
        </a>,
      )
    } else if (part) {
      out.push(part)
    }
  }
  return <>{out}</>
}

export function timeAgo(iso: string): string {
  const sec = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000))
  if (sec < 60) return t('time.justNow')
  const min = Math.floor(sec / 60)
  if (min < 60) return t('time.minutes', { n: min })
  const hr = Math.floor(min / 60)
  if (hr < 24) return t('time.hours', { n: hr })
  const day = Math.floor(hr / 24)
  if (day < 30) return t('time.days', { n: day })
  return formatDate(iso)
}

export function formatDate(iso: string): string {
  const locale = getLang() === 'vi' ? 'vi-VN' : 'en-US'
  return new Date(iso).toLocaleDateString(locale, { month: 'short', day: 'numeric', year: 'numeric' })
}

export function postParam(p: { id: number; slug: string }) {
  return p.slug ? `${p.id}-${p.slug}` : String(p.id)
}
