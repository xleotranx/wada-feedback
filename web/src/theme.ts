import { useEffect, useState } from 'react'

export type ThemePreference = 'system' | 'light' | 'dark'
export type ResolvedTheme = 'light' | 'dark'

const STORAGE_KEY = 'theme'
const listeners = new Set<() => void>()

export function getThemePreference(): ThemePreference {
  try {
    const stored = localStorage.getItem(STORAGE_KEY)
    if (stored === 'light' || stored === 'dark') return stored
  } catch {
    // ignore storage errors in restricted browsing modes
  }
  if (typeof document !== 'undefined') {
    const attr = document.documentElement.dataset.theme
    if (attr === 'light' || attr === 'dark') return attr
  }
  return 'system'
}

function getSystemTheme(): ResolvedTheme {
  if (typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)').matches) {
    return 'dark'
  }
  return 'light'
}

export function resolveTheme(pref: ThemePreference): ResolvedTheme {
  return pref === 'system' ? getSystemTheme() : pref
}

export function setThemePreference(pref: ThemePreference) {
  if (typeof document !== 'undefined') {
    if (pref === 'system') {
      delete document.documentElement.dataset.theme
    } else {
      document.documentElement.dataset.theme = pref
    }
  }
  try {
    if (pref === 'system') {
      localStorage.removeItem(STORAGE_KEY)
    } else {
      localStorage.setItem(STORAGE_KEY, pref)
    }
  } catch {
    // ignore storage errors in restricted browsing modes
  }
  listeners.forEach((fn) => fn())
}

export function useTheme() {
  const [preference, setPreferenceState] = useState<ThemePreference>(getThemePreference)
  const [resolved, setResolved] = useState<ResolvedTheme>(() => resolveTheme(getThemePreference()))

  useEffect(() => {
    const sync = () => {
      const next = getThemePreference()
      setPreferenceState(next)
      setResolved(resolveTheme(next))
    }
    listeners.add(sync)

    const mq = typeof window !== 'undefined' ? window.matchMedia?.('(prefers-color-scheme: dark)') : undefined
    mq?.addEventListener?.('change', sync)
    window.addEventListener?.('storage', sync)
    return () => {
      listeners.delete(sync)
      mq?.removeEventListener?.('change', sync)
      window.removeEventListener?.('storage', sync)
    }
  }, [])

  function toggle() {
    setThemePreference(resolved === 'dark' ? 'light' : 'dark')
  }

  return { preference, resolved, setPreference: setThemePreference, toggle }
}
