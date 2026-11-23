import type { ReactNode } from 'react'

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
  if (sec < 60) return 'just now'
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min}m ago`
  const hr = Math.floor(min / 60)
  if (hr < 24) return `${hr}h ago`
  const day = Math.floor(hr / 24)
  if (day < 30) return `${day}d ago`
  return new Date(iso).toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })
}

export function postParam(p: { id: number; slug: string }) {
  return p.slug ? `${p.id}-${p.slug}` : String(p.id)
}
