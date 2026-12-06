import { useEffect, useMemo, useSyncExternalStore } from 'react'
import { t } from './i18n'

/** Names the current page in the tab, so history entries and tabs tell routes apart. */
export function useDocumentTitle(title: string) {
  useEffect(() => {
    document.title = title
  }, [title])
}

/** Pages a detail view can lead back to. Labels are translated at read time. */
const RETURN_PATHS = new Set(['/', '/roadmap', '/changelog', '/notifications'])
let returnPath = '/'

/** Remembers the list page in view, so a detail page's back link returns there. */
export function rememberReturnPath(path: string) {
  if (RETURN_PATHS.has(path)) returnPath = path
}

/** Back link for a detail page: the last list page visited, else the board. */
export function getReturnLink(): { href: string; label: string } {
  if (returnPath === '/roadmap') return { href: '/roadmap', label: t('common.roadmap') }
  if (returnPath === '/changelog') return { href: '/changelog', label: t('common.changelog') }
  if (returnPath === '/notifications') return { href: '/notifications', label: t('notifications.pageTitle') }
  return { href: '/', label: t('common.allIdeas') }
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

/** Parse a URL fragment such as "#u=1&token=x" into a plain object. */
export function parseFragment(fragment: string): Record<string, string> {
  const raw = fragment.startsWith('#') ? fragment.slice(1) : fragment
  return raw ? Object.fromEntries(new URLSearchParams(raw)) : {}
}

/** Reactive parsed query parameters for the current route. */
const SEARCH_EVENTS = ['popstate', 'pushState', 'replaceState', 'hashchange'] as const

function subscribeSearch(onChange: () => void) {
  for (const event of SEARCH_EVENTS) window.addEventListener(event, onChange)
  return () => {
    for (const event of SEARCH_EVENTS) window.removeEventListener(event, onChange)
  }
}

// Read location.search raw: wouter's useSearch() pre-decodes it, so a redirect
// value that is itself percent-encoded would be decoded twice.
const rawSearch = () => window.location.search

export function useSearchParams(): Record<string, string> {
  const raw = useSyncExternalStore(subscribeSearch, rawSearch, () => '')
  return useMemo(() => parseSearch(raw), [raw])
}

/** Only allow same-site relative paths (matches Go service.SafeRedirect). */
export function safeRedirect(raw: unknown): string | undefined {
  if (
    typeof raw !== 'string' ||
    // Browsers strip tabs/newlines while resolving a URL, so "/\t/evil.com"
    // would become the protocol-relative "//evil.com".
    /[\u0000-\u001f\u007f]/.test(raw) ||
    !raw.startsWith('/') ||
    raw.startsWith('//') ||
    raw.includes('\\') ||
    raw.startsWith('/api/')
  ) {
    return undefined
  }
  return raw
}
