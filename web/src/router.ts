import { useEffect, useMemo, useSyncExternalStore } from 'react'
import { t } from './i18n'

export const useDocumentTitle = (title: string) => { useEffect(() => { document.title = title }, [title]) }

const RETURN_PATHS = new Set(['/', '/roadmap', '/changelog', '/notifications'])
let returnTarget: { path: string; href: string } = { path: '/', href: '/' }
export const rememberReturnPath = (path: string, search = '') => {
  if (!RETURN_PATHS.has(path)) return
  const qs = search ? (search.startsWith('?') ? search : `?${search}`) : ''
  returnTarget = { path, href: `${path}${qs}` }
}

export function getReturnLink(): { href: string; label: string } {
  if (returnTarget.path === '/roadmap') return { href: returnTarget.href, label: t('common.roadmap') }
  if (returnTarget.path === '/changelog') return { href: returnTarget.href, label: t('common.changelog') }
  if (returnTarget.path === '/notifications') return { href: returnTarget.href, label: t('notifications.pageTitle') }
  return { href: returnTarget.href, label: t('common.allIdeas') }
}

export function buildUrl(path: string, search?: Record<string, string | undefined>): string {
  if (!search) return path
  const qs = new URLSearchParams()
  for (const [k, v] of Object.entries(search)) if (v !== undefined && v !== '') qs.set(k, v)
  const s = qs.toString()
  return s ? `${path}?${s}` : path
}

export const parseSearch = (searchStr: string): Record<string, string> => Object.fromEntries(new URLSearchParams(searchStr))
export function parseFragment(fragment: string): Record<string, string> {
  const raw = fragment.startsWith('#') ? fragment.slice(1) : fragment
  return raw ? Object.fromEntries(new URLSearchParams(raw)) : {}
}

const SEARCH_EVENTS = ['popstate', 'pushState', 'replaceState', 'hashchange'] as const
function subscribeSearch(onChange: () => void) {
  for (const ev of SEARCH_EVENTS) window.addEventListener(ev, onChange)
  return () => { for (const ev of SEARCH_EVENTS) window.removeEventListener(ev, onChange) }
}
const rawSearch = () => window.location.search

export function useSearchParams(): Record<string, string> {
  const raw = useSyncExternalStore(subscribeSearch, rawSearch, () => '')
  return useMemo(() => parseSearch(raw), [raw])
}

export function safeRedirect(raw: unknown): string | undefined {
  if (typeof raw !== 'string' || /[\u0000-\u001f\u007f]/.test(raw) || !raw.startsWith('/') || raw.startsWith('//') || raw.includes('\\') || raw === '/api' || raw.startsWith('/api/')) return undefined
  return raw
}
