import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { Suspense } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { EmbedPage } from './embed'

describe('EmbedPage', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    window.history.pushState({}, '', '/')
  })

  it('opens the requested tab and offers popup sign-in to guests', async () => {
    window.history.pushState({}, '', '/embed?tab=new')
    const open = vi.spyOn(window, 'open').mockImplementation(() => null)
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: null,
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [] },
          })
        }
        throw new Error(`unexpected ${url}`)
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
    expect(screen.getByText('Sign in to share an idea.')).toBeTruthy()
    fireEvent.click(screen.getAllByRole('button', { name: 'Sign in' })[0]!)

    expect(open).toHaveBeenCalledWith('/embed-auth', 'wada-embed-auth', expect.stringContaining('popup'))
  })
})
