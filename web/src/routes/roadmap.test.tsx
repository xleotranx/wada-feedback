import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { Suspense } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { RoadmapPage } from './roadmap'

const post = {
  id: 1,
  slug: 'csv-export',
  title: 'CSV export',
  status: 'planned',
  response: 'On the Q1 list.',
  votes: 3,
  comments: 0,
  voted: false,
  author: { id: 2, name: 'Lan' },
  createdAt: '2026-01-01T00:00:00Z',
}

describe('Roadmap move panel', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('preserves a response draft when the panel is closed and reopened', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({ user: { id: 9, email: 'a@b.co', name: 'Admin', isAdmin: true }, siteName: 'Acme' })
        }
        if (url === '/api/roadmap') return json({ planned: [post], inProgress: [], done: [] })
        if (url === '/api/posts/1') return json(post)
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <RoadmapPage />
        </Suspense>
      </QueryClientProvider>,
    )

    const summary = await screen.findByText('Move')
    const details = summary.closest('details') as HTMLDetailsElement
    fireEvent.click(summary)
    const textarea = (await screen.findByLabelText('Official response (optional)')) as HTMLTextAreaElement
    await waitFor(() => expect(textarea.value).toBe('On the Q1 list.'))

    fireEvent.change(textarea, { target: { value: 'A draft update.' } })
    fireEvent.click(summary)
    expect(details.open).toBe(false)
    fireEvent.click(summary)
    expect(textarea.value).toBe('A draft update.')
  })
})
