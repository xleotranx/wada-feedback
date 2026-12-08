import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { Suspense } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { EmbedPage } from './embed'

describe('EmbedPage', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    sessionStorage.clear()
    window.history.pushState({}, '', '/')
  })

  it('opens the requested tab, preserves guest draft across sign-in, and auto-submits once authenticated', async () => {
    window.history.pushState({}, '', '/embed?tab=new')
    const open = vi.spyOn(window, 'open').mockImplementation(() => null)
    let signedIn = false
    let postedTitle = ''
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: signedIn ? { id: 3, email: 'lan@example.com', name: 'Lan' } : null,
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [] },
          })
        }
        if (url === '/api/posts' && init?.method === 'POST') {
          postedTitle = (JSON.parse(String(init.body)) as { title: string }).title
          return json({ id: 9, slug: 'keyboard-shortcuts', title: postedTitle, status: 'open', votes: 1, comments: 0, voted: true, author: { id: 3, name: 'Lan' }, createdAt: '2026-01-01T00:00:00Z' })
        }
        if (url.startsWith('/api/posts')) return json({ posts: [] })
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    const view = render(
      <QueryClientProvider client={qc}>
        <Suspense fallback={<p>loading</p>}>
          <EmbedPage />
        </Suspense>
      </QueryClientProvider>,
    )

    expect((await screen.findByRole('button', { name: 'Share an idea' })).getAttribute('aria-pressed')).toBe('true')
    const title = screen.getByLabelText('Title') as HTMLInputElement
    fireEvent.change(title, { target: { value: 'Keyboard shortcuts' } })
    fireEvent.click(screen.getByRole('button', { name: 'Sign in & post' }))

    expect(open).toHaveBeenCalledWith('/embed-auth', 'wada-embed-auth', expect.stringContaining('popup'))
    expect(JSON.parse(sessionStorage.getItem('wada_embed_draft') ?? '{}')).toMatchObject({ title: 'Keyboard shortcuts', submit: true })

    // Simulate popup auth completion without losing the draft.
    signedIn = true
    await qc.invalidateQueries({ queryKey: ['me'] })
    await waitFor(() => expect(postedTitle).toBe('Keyboard shortcuts'))
    view.unmount()
  })
})
