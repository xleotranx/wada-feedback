import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { meQuery } from '../api/queries'
import type { Me } from '../api/types'
import { VoteButton } from './VoteButton'

const post = {
  id: 1,
  title: 'Dark mode',
  status: 'open',
  votes: 3,
  voted: false,
  author: { id: 2, name: 'Lan' },
  createdAt: '2026-01-01T00:00:00Z',
}

function client() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  qc.setQueryData<Me>(meQuery.queryKey, {
    user: { id: 9, email: 'a@b.co', name: 'Admin', isAdmin: false, notify: true },
    siteName: 'Acme',
  })
  return qc
}

describe('VoteButton', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('ignores a second click while the vote request is in flight', async () => {
    let finish!: (response: Response) => void
    const fetchMock = vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          finish = resolve
        }),
    )
    vi.stubGlobal('fetch', fetchMock)

    render(
      <QueryClientProvider client={client()}>
        <VoteButton post={post} />
      </QueryClientProvider>,
    )

    const button = screen.getByRole('button', { name: 'Vote for Dark mode (3)' })
    fireEvent.click(button)
    await waitFor(() => expect((button as HTMLButtonElement).disabled).toBe(true))
    fireEvent.click(button)

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(button.getAttribute('aria-busy')).toBe('true')

    finish(new Response(JSON.stringify({ voted: true, votes: 4 }), { status: 200 }))
    await waitFor(() => expect((button as HTMLButtonElement).disabled).toBe(false))
  })
})
