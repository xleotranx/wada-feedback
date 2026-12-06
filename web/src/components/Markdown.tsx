import type { ReactNode } from 'react'
import { Linkify } from './text'
import s from './Markdown.module.css'

// A deliberately small Markdown subset rendered as React nodes, never HTML:
// fenced code, headings, lists, quotes, bold, italic, inline code, and links.
// Raw HTML stays text, and only http(s) links become anchors.

const INLINE_RE =
  /(`[^`\n]+`|\*\*[^*\n]+\*\*|\*[^*\n]+\*|\[[^\]\n]+\]\(https?:\/\/(?:[^\s()]|\([^\s()]*\))+\))/gi
const LINK_RE = /^\[([^\]]+)\]\((https?:\/\/(?:[^\s()]|\([^\s()]*\))+)\)$/i

function inline(text: string, key = 'i', autolink = true): ReactNode[] {
  const out: ReactNode[] = []
  let last = 0
  for (const match of text.matchAll(INLINE_RE)) {
    const at = match.index ?? 0
    if (at > last) {
      const plain = text.slice(last, at)
      out.push(autolink ? <Linkify key={`${key}t${last}`} text={plain} /> : plain)
    }
    const token = match[0]
    if (token.startsWith('`')) {
      out.push(<code key={`${key}c${at}`}>{token.slice(1, -1)}</code>)
    } else if (token.startsWith('**')) {
      out.push(<strong key={`${key}b${at}`}>{inline(token.slice(2, -2), `${key}b${at}`, autolink)}</strong>)
    } else if (token.startsWith('*')) {
      out.push(<em key={`${key}e${at}`}>{inline(token.slice(1, -1), `${key}e${at}`, autolink)}</em>)
    } else {
      const link = LINK_RE.exec(token)
      // A link label must not create a second anchor inside the first one.
      if (link && autolink) {
        out.push(
          <a key={`${key}a${at}`} href={link[2]} target="_blank" rel="noopener noreferrer nofollow ugc">
            {inline(link[1]!, `${key}a${at}`, false)}
          </a>,
        )
      } else {
        out.push(token)
      }
    }
    last = at + token.length
  }
  if (last < text.length) {
    const plain = text.slice(last)
    out.push(autolink ? <Linkify key={`${key}t${last}`} text={plain} /> : plain)
  }
  return out
}

function isBlockStart(line: string): boolean {
  return (
    /^```/.test(line) ||
    /^#{1,3}\s+/.test(line) ||
    /^>\s?/.test(line) ||
    /^\s*[-*]\s+/.test(line) ||
    /^\s*\d+[.)]\s+/.test(line)
  )
}

export function Markdown({ text }: { text: string }) {
  const lines = text.replace(/\r\n/g, '\n').split('\n')
  const blocks: ReactNode[] = []
  let i = 0
  let key = 0

  while (i < lines.length) {
    const line = lines[i]!
    if (!line.trim()) {
      i++
      continue
    }

    const fence = /^```[^\s]*\s*$/.exec(line)
    if (fence) {
      const code: string[] = []
      i++
      while (i < lines.length && !/^```\s*$/.test(lines[i]!)) {
        code.push(lines[i]!)
        i++
      }
      if (i < lines.length) i++
      blocks.push(
        <pre key={key++} className={s.code}>
          <code>{code.join('\n')}</code>
        </pre>,
      )
      continue
    }

    const heading = /^(#{1,3})\s+(.+)$/.exec(line)
    if (heading) {
      const Tag = (`h${heading[1]!.length + 1}` as 'h2' | 'h3' | 'h4')
      blocks.push(
        <Tag key={key++} className={s.heading}>
          {inline(heading[2]!, `h${key}`)}
        </Tag>,
      )
      i++
      continue
    }

    if (/^>\s?/.test(line)) {
      const quote: string[] = []
      while (i < lines.length && /^>\s?/.test(lines[i]!)) {
        quote.push(lines[i]!.replace(/^>\s?/, ''))
        i++
      }
      blocks.push(
        <blockquote key={key++} className={s.quote}>
          {inline(quote.join('\n'), `q${key}`)}
        </blockquote>,
      )
      continue
    }

    if (/^\s*[-*]\s+/.test(line)) {
      const items: string[] = []
      while (i < lines.length && /^\s*[-*]\s+/.test(lines[i]!)) {
        items.push(lines[i]!.replace(/^\s*[-*]\s+/, ''))
        i++
      }
      blocks.push(
        <ul key={key++} className={s.list}>
          {items.map((item, n) => (
            <li key={n}>{inline(item, `u${key}-${n}`)}</li>
          ))}
        </ul>,
      )
      continue
    }

    if (/^\s*\d+[.)]\s+/.test(line)) {
      const items: string[] = []
      while (i < lines.length && /^\s*\d+[.)]\s+/.test(lines[i]!)) {
        items.push(lines[i]!.replace(/^\s*\d+[.)]\s+/, ''))
        i++
      }
      blocks.push(
        <ol key={key++} className={s.list}>
          {items.map((item, n) => (
            <li key={n}>{inline(item, `o${key}-${n}`)}</li>
          ))}
        </ol>,
      )
      continue
    }

    const paragraph: string[] = []
    while (i < lines.length) {
      const next = lines[i]!
      if (!next.trim() || (paragraph.length > 0 && isBlockStart(next))) break
      paragraph.push(next)
      i++
    }
    blocks.push(
      <p key={key++} className={s.paragraph}>
        {inline(paragraph.join('\n'), `p${key}`)}
      </p>,
    )
  }

  return <div className={s.md}>{blocks}</div>
}
