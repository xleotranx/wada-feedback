import { useEffect, useState } from 'react'

export type ThemePreference = 'system' | 'light' | 'dark'
export type ResolvedTheme = 'light' | 'dark'
const STORAGE_KEY = 'theme', listeners = new Set<() => void>()

export function getThemePreference(): ThemePreference {
  try {
    const stored = localStorage.getItem(STORAGE_KEY)
    if (stored === 'light' || stored === 'dark') return stored
  } catch {}
  if (typeof document !== 'undefined') {
    const attr = document.documentElement.dataset.theme
    if (attr === 'light' || attr === 'dark') return attr
  }
  return 'system'
}

const getSystemTheme = (): ResolvedTheme =>
  typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'

export const resolveTheme = (pref: ThemePreference): ResolvedTheme => (pref === 'system' ? getSystemTheme() : pref)

export function setThemePreference(pref: ThemePreference) {
  if (typeof document !== 'undefined') {
    if (pref === 'system') delete document.documentElement.dataset.theme
    else document.documentElement.dataset.theme = pref
  }
  try {
    if (pref === 'system') localStorage.removeItem(STORAGE_KEY)
    else localStorage.setItem(STORAGE_KEY, pref)
  } catch {}
  listeners.forEach((fn) => fn())
}

export function useTheme() {
  const [preference, setPreferenceState] = useState<ThemePreference>(getThemePreference)
  const [resolved, setResolved] = useState<ResolvedTheme>(() => resolveTheme(getThemePreference()))
  useEffect(() => {
    const sync = () => { const n = getThemePreference(); setPreferenceState(n); setResolved(resolveTheme(n)) }
    listeners.add(sync)
    const mq = typeof window !== 'undefined' ? window.matchMedia?.('(prefers-color-scheme: dark)') : undefined
    mq?.addEventListener?.('change', sync); window.addEventListener?.('storage', sync)
    return () => { listeners.delete(sync); mq?.removeEventListener?.('change', sync); window.removeEventListener?.('storage', sync) }
  }, [])
  return { preference, resolved, setPreference: setThemePreference, toggle: () => setThemePreference(resolved === 'dark' ? 'light' : 'dark') }
}
