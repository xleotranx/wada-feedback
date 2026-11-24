import { useEffect, useMemo } from 'react'
import { useSearch } from 'wouter'

/** Names the current page in the tab, so history entries and tabs tell routes apart. */
export function useDocumentTitle(title: string) {
  useEffect(() => {
    document.title = title
  }, [title])
}

/** Pages a detail view can lead back to, with the label that names them. */
const BOARD_LINK = { href: '/', label: 'All ideas' }
const RETURN_LINKS: Record<string, { href: string; label: string }> = {
  '/': BOARD_LINK,
  '/roadmap': { href: '/roadmap', label: 'Roadmap' },
}
let returnLink: { href: string; label: string } | undefined

/** Remembers the list page in view, so a detail page's back link returns there. */
export function rememberReturnPath(path: string) {
  const link = RETURN_LINKS[path]
  if (link) returnLink = link
}

/** Back link for a detail page: the last list page visited, else the board. */
export function getReturnLink(): { href: string; label: string } {
  return returnLink ?? BOARD_LINK
}

/** Build a relative URL with optional query parameters (omitting empty/undefined values). */
export function buildUrl(path: string, search?: Record<string, string | undefined>): string {
  if (!search) return path
  const qs = new URLSearchParams()
  for (const [k, v] of Object.entries(search)) {
    if (v !== undefined && v !== '') qs.set(k, v)
  }
  const s = qs.toString()
  return s ? `${path}?${s}` : path
}

/** Parse a query string into a plain object. */
export function parseSearch(searchStr: string): Record<string, string> {
  return Object.fromEntries(new URLSearchParams(searchStr))
}

/** Reactive parsed query parameters for the current route. */
export function useSearchParams(): Record<string, string> {
  const raw = useSearch()
  return useMemo(() => parseSearch(raw), [raw])
}

/** Only allow same-site relative paths (mirrors Go service.SafeRedirect). */
export function safeRedirect(raw: unknown): string | undefined {
  if (
    typeof raw !== 'string' ||
    !raw.startsWith('/') ||
    raw.startsWith('//') ||
    raw.startsWith('/\\') ||
    raw.startsWith('/api/')
  ) {
    return undefined
  }
  return raw
}
