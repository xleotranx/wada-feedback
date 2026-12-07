import type { ReactNode } from 'react'
import { Linkify } from './text'
import s from './Markdown.module.css'

const INLINE_RE = /(`[^`\n]+`|\*\*[^*\n]+\*\*|\*[^*\n]+\*|\[[^\]\n]+\]\(https?:\/\/(?:[^\s()]|\([^\s()]*\))+\))/gi
const LINK_RE = /^\[([^\]]+)\]\((https?:\/\/(?:[^\s()]|\([^\s()]*\))+)\)$/i

function inline(text: string, key = 'i', autolink = true): ReactNode[] {
  const out: ReactNode[] = []
  let last = 0
  for (const match of text.matchAll(INLINE_RE)) {
    const at = match.index ?? 0
    if (at > last) { const plain = text.slice(last, at); out.push(autolink ? <Linkify key={`${key}t${last}`} text={plain} /> : plain) }
    const tok = match[0]
    if (tok.startsWith('`')) out.push(<code key={`${key}c${at}`}>{tok.slice(1, -1)}</code>)
    else if (tok.startsWith('**')) out.push(<strong key={`${key}b${at}`}>{inline(tok.slice(2, -2), `${key}b${at}`, autolink)}</strong>)
    else if (tok.startsWith('*')) out.push(<em key={`${key}e${at}`}>{inline(tok.slice(1, -1), `${key}e${at}`, autolink)}</em>)
    else {
      const link = LINK_RE.exec(tok)
      out.push(link && autolink ? <a key={`${key}a${at}`} href={link[2]} target="_blank" rel="noopener noreferrer nofollow ugc">{inline(link[1]!, `${key}a${at}`, false)}</a> : tok)
    }
    last = at + tok.length
  }
  if (last < text.length) { const plain = text.slice(last); out.push(autolink ? <Linkify key={`${key}t${last}`} text={plain} /> : plain) }
  return out
}

const isBlockStart = (l: string) => /^```|^#{1,3}\s+|^>\s?|^\s*(?:[-*]|\d+[.)])\s+/.test(l)

export function Markdown({ text }: { text: string }) {
  const lines = text.replace(/\r\n/g, '\n').split('\n'), blocks: ReactNode[] = []
  let i = 0, key = 0
  const takeWhile = (re: RegExp, strip?: RegExp) => {
    const out: string[] = []
    while (i < lines.length && re.test(lines[i]!)) { out.push(strip ? lines[i]!.replace(strip, '') : lines[i]!); i++ }
    return out
  }
  while (i < lines.length) {
    const line = lines[i]!
    if (!line.trim()) { i++; continue }
    if (/^```[^\s]*\s*$/.test(line)) {
      i++; const code = takeWhile(/^(?!```\s*$).*/)
      if (i < lines.length) i++
      blocks.push(<pre key={key++} className={s.code}><code>{code.join('\n')}</code></pre>)
    } else if (/^(#{1,3})\s+(.+)$/.test(line)) {
      const m = /^(#{1,3})\s+(.+)$/.exec(line)!, Tag = `h${m[1]!.length + 1}` as 'h2' | 'h3' | 'h4'
      blocks.push(<Tag key={key++} className={s.heading}>{inline(m[2]!, `h${key}`)}</Tag>); i++
    } else if (/^>\s?/.test(line)) {
      blocks.push(<blockquote key={key++} className={s.quote}>{inline(takeWhile(/^>\s?/, /^>\s?/).join('\n'), `q${key}`)}</blockquote>)
    } else if (/^\s*[-*]\s+/.test(line)) {
      const items = takeWhile(/^\s*[-*]\s+/, /^\s*[-*]\s+/)
      blocks.push(<ul key={key++} className={s.list}>{items.map((it, n) => <li key={n}>{inline(it, `u${key}-${n}`)}</li>)}</ul>)
    } else if (/^\s*\d+[.)]\s+/.test(line)) {
      const items = takeWhile(/^\s*\d+[.)]\s+/, /^\s*\d+[.)]\s+/)
      blocks.push(<ol key={key++} className={s.list}>{items.map((it, n) => <li key={n}>{inline(it, `o${key}-${n}`)}</li>)}</ol>)
    } else {
      const para: string[] = []
      while (i < lines.length && lines[i]!.trim() && !(para.length > 0 && isBlockStart(lines[i]!))) { para.push(lines[i]!); i++ }
      blocks.push(<p key={key++} className={s.paragraph}>{inline(para.join('\n'), `p${key}`)}</p>)
    }
  }
  return <div className={s.md}>{blocks}</div>
}
