import type { ReactNode } from 'react'
import { getLang, t } from '../i18n'

// Auto-links http(s):// URLs in plain text. No Markdown, no HTML parsing, no XSS surface.
const URL_RE = /https?:\/\/[^\s<>'"]+/gi

/** Trailing prose punctuation, including a closing paren the URL did not open. */
function trimUrl(raw: string): string {
  let url = raw.replace(/[.,!?;:'"\]}]+$/, '')
  while (url.endsWith(')') && (url.match(/\(/g)?.length ?? 0) < (url.match(/\)/g)?.length ?? 0)) {
    url = url.slice(0, -1)
  }
  return url
}

export function Linkify({ text }: { text: string }) {
  const out: ReactNode[] = []
  let last = 0
  let key = 0
  for (const match of text.matchAll(URL_RE)) {
    const url = trimUrl(match[0])
    if (!url) continue
    const at = match.index ?? 0
    if (at > last) out.push(text.slice(last, at))
    out.push(
      <a key={key++} href={url} target="_blank" rel="noopener noreferrer nofollow ugc">
        {url}
      </a>,
    )
    last = at + url.length
  }
  if (last < text.length) out.push(text.slice(last))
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

/** Markdown → one line of plain text, for previews that clamp (roadmap cards). */
export function plainText(md: string): string {
  return md
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, ' ')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/^\s{0,3}(#{1,6}|>|[-*+]|\d+\.)\s+/gm, '')
    .replace(/(\*\*|__|\*|_|`|~~)/g, '')
    .replace(/\s+/g, ' ')
    .trim()
}
