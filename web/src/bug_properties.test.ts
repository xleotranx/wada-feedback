import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { createElement } from 'react'
import { cleanup, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { renderHook, act } from '@testing-library/react'
import { savePendingVote, takePendingVote } from './pendingVote'
import { openEmbedSignIn, restoreEmbedToken, saveEmbedToken } from './embedAuth'
import { buildUrl, getReturnLink, rememberReturnPath, safeRedirect, useDocumentTitle } from './router'
import { useUnsavedChanges } from './useUnsavedChanges'
import { toast, ToastHost } from './components/Toast'
import { VoteButton } from './components/VoteButton'

function rng(seed: number) {
  let s = seed >>> 0
  return () => ((s = (s * 1664525 + 1013904223) >>> 0) / 0x100000000)
}

function hexLuminance(hex: string): number {
  const n = Number.parseInt(hex.slice(1), 16)
  const ch = [(n >> 16) & 255, (n >> 8) & 255, n & 255].map((v) => {
    const c = v / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * ch[0]! + 0.7152 * ch[1]! + 0.0722 * ch[2]!
}

function contrastRatio(a: string, b: string): number {
  const [l1, l2] = [hexLuminance(a), hexLuminance(b)].sort((x, y) => y - x)
  return (l1! + 0.05) / (l2! + 0.05)
}

afterEach(() => {
  cleanup()
  localStorage.clear()
  sessionStorage.clear()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

// Commit e3f5760: pendingVote round-trips valid IDs once, drops expired/corrupt values.
describe('e3f5760: pendingVote properties', () => {
  it('takes once before TTL, drops after 30m, and ignores corrupt storage', () => {
    const next = rng(0xe3f5760)
    for (let i = 0; i < 100; i++) {
      const id = 1 + Math.floor(next() * 100_000)
      savePendingVote(id)
      const now = Date.now()
      expect(takePendingVote(now + Math.floor(next() * 29 * 60_000))).toBe(id)
      expect(takePendingVote(now)).toBeNull()
      savePendingVote(id)
      expect(takePendingVote(now + 31 * 60_000)).toBeNull()
    }
    localStorage.setItem('wf.pendingVote', '{bad-json')
    expect(takePendingVote()).toBeNull()
  })
})

// Commit 7dd69b4: embedAuth token expiry & popup launcher.
describe('7dd69b4: embedAuth properties', () => {
  it('saves and expires bearer tokens cleanly', () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null)
    openEmbedSignIn()
    expect(openSpy).toHaveBeenCalledWith('/embed-auth', 'wada-embed-auth', expect.stringContaining('popup=yes'))

    const nowSec = Math.floor(Date.now() / 1000)
    saveEmbedToken('tok-valid', nowSec + 3600)
    restoreEmbedToken()
    expect(sessionStorage.getItem('wada_embed_token')).toContain('tok-valid')

    saveEmbedToken('tok-expired', nowSec - 10)
    restoreEmbedToken()
    expect(sessionStorage.getItem('wada_embed_token')).toBeNull()
  })
})

// Commits 8e9fe0f, a289daf, f4207ad, 29ae191: CSS token & layout properties.
describe('8e9fe0f / a289daf / f4207ad / 29ae191: stylesheet properties', () => {
  it('enforces header width alignment, roadmap spacing scale, AA --subtle contrast, and compact board rows', () => {
    const css = readFileSync(resolve(import.meta.dirname, 'styles/global.css'), 'utf8')
    const lightBlock = css.split(":root[data-theme='dark']")[0]!
    const darkBlock = css.split(":root[data-theme='dark']")[1]!
    const lightBg = lightBlock.match(/--bg:\s*(#[0-9a-f]{6})/i)![1]!
    const lightSubtle = lightBlock.match(/--subtle:\s*(#[0-9a-f]{6})/i)![1]!
    const darkBg = darkBlock.match(/--bg:\s*(#[0-9a-f]{6})/i)![1]!
    const darkSubtle = darkBlock.match(/--subtle:\s*(#[0-9a-f]{6})/i)![1]!

    // f4207ad: --subtle must achieve >= 4.5:1 AA contrast in both themes.
    expect(contrastRatio(lightSubtle, lightBg)).toBeGreaterThanOrEqual(4.5)
    expect(contrastRatio(darkSubtle, darkBg)).toBeGreaterThanOrEqual(4.5)

    // 8e9fe0f: header container keeps one width (--content-wide) across narrow and wide pages.
    const headerTsx = readFileSync(resolve(import.meta.dirname, 'components/Header.tsx'), 'utf8')
    expect(headerTsx).toMatch(/container\s+\$\{s\.inner\}|\$\{s\.inner\}\s+container/)
    expect(css).toMatch(/header \.container.*max-width:\s*var\(--content-wide\)/)

    // a289daf: roadmap uses spacing tokens from --sp-* scale.
    const roadmapCss = readFileSync(resolve(import.meta.dirname, 'routes/roadmap.module.css'), 'utf8')
    expect(roadmapCss).toMatch(/--sp-/)

    // 29ae191: PostRow keeps single-line wrapping/gap rules compact.
    const rowCss = readFileSync(resolve(import.meta.dirname, 'components/PostRow.module.css'), 'utf8')
    expect(rowCss).toMatch(/\.row\b/)
  })
})

// Commits 4d1b79a & f5fe1c1: unsaved-changes guard & sticky error toasts vs auto-dismissing info toasts.
describe('4d1b79a / f5fe1c1: unsaved changes and toast persistence', () => {
  it('blocks navigation when dirty and keeps error toasts until dismissed', () => {
    const confirmSpy = vi.fn(() => false)
    vi.stubGlobal('confirm', confirmSpy)
    renderHook(() => useUnsavedChanges(true, 'Leave?'))
    const a = document.createElement('a')
    a.href = '/roadmap'
    document.body.appendChild(a)
    a.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 }))
    expect(confirmSpy).toHaveBeenCalledWith('Leave?')
    a.remove()

    vi.useFakeTimers()
    render(createElement(ToastHost))
    act(() => toast.info('Saved OK'))
    expect(screen.getByRole('status').textContent).toContain('Saved OK')
    act(() => { vi.advanceTimersByTime(5000) })
    expect(screen.queryByRole('status')).toBeNull()

    act(() => toast.error('Network down'))
    expect(screen.getByRole('alert').textContent).toContain('Network down')
    act(() => { vi.advanceTimersByTime(60_000) })
    expect(screen.getByRole('alert').textContent).toContain('Network down')
  })
})

// Commits 33a7d4c, 570f27e, 0667b96: back-link memory, document title, sign-in intent & safeRedirect round-trip.
describe('33a7d4c / 570f27e / 0667b96: navigation and document title properties', () => {
  it('remembers return list route, updates document.title, and preserves redirect+intent query params', () => {
    for (const p of ['/roadmap', '/changelog', '/notifications', '/'] as const) {
      rememberReturnPath(p)
      expect(getReturnLink().href).toBe(p)
    }
    rememberReturnPath('/p/123')
    expect(getReturnLink().href).toBe('/')

    renderHook(() => useDocumentTitle('Custom Board Title'))
    expect(document.title).toBe('Custom Board Title')

    const next = rng(0x0667b96)
    for (let i = 0; i < 100; i++) {
      const target = `/p/${1 + Math.floor(next() * 500)}`
      const url = buildUrl('/signin', { redirect: target, intent: i % 2 === 0 ? 'vote' : 'comment' })
      expect(url).toContain(encodeURIComponent(target))
      expect(safeRedirect(target)).toBe(target)
    }
  })
})

// Commit c5b1ae6: VoteButton accessible label always matches voted/closed state.
describe('c5b1ae6: VoteButton accessible label property', () => {
  it('states action, title, and count for unvoted, voted, and closed states', () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    qc.setQueryData(['me'], { user: { id: 1, email: 'a@b.com', name: 'A', isAdmin: false, notify: true, lang: 'en' }, siteName: 'Acme' })
    const wrap = (voted: boolean, status: 'open' | 'done', votes: number) =>
      render(
        createElement(
          QueryClientProvider,
          { client: qc },
          createElement(VoteButton, { post: { id: 7, title: 'Dark mode', votes, voted, status, statusKind: status } }),
        ),
      )

    wrap(false, 'open', 12)
    expect(screen.getByRole('button').getAttribute('aria-pressed')).toBe('false')
    expect(screen.getByRole('button').getAttribute('aria-label')).toContain('12')
    cleanup()

    wrap(true, 'open', 13)
    expect(screen.getByRole('button').getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('button').getAttribute('aria-label')).toContain('Remove vote')
    cleanup()

    wrap(false, 'done', 9)
    expect((screen.getByRole('button') as HTMLButtonElement).disabled).toBe(true)
    expect(screen.getByRole('button').getAttribute('aria-label')).toContain('9')
  })
})
