import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { Suspense } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { EmbedPage } from './embed'

describe('EmbedPage', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    window.history.pushState({}, '', '/')
  })

  it('opens the requested tab and returns guests to it after sign-in', async () => {
    window.history.pushState({}, '', '/embed?tab=new')
    let linkBody: Record<string, unknown> | undefined
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: null,
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [] },
          })
        }
        if (url === '/api/auth/magic-link') {
          linkBody = JSON.parse(String(init?.body)) as Record<string, unknown>
          return json({ ok: true })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <EmbedPage />
        </Suspense>
      </QueryClientProvider>,
    )

    expect((await screen.findByRole('button', { name: 'Share an idea' })).getAttribute('aria-pressed')).toBe('true')
    fireEvent.change(screen.getByLabelText('Email address'), { target: { value: 'guest@example.com' } })
    fireEvent.click(screen.getByRole('button', { name: 'Email me a sign-in link' }))

    await waitFor(() => expect(linkBody?.redirect).toBe('/embed?tab=new'))
  })
})
