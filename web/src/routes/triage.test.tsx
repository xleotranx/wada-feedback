import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { Suspense } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { TriagePage } from './triage'

const post = {
  id: 1,
  slug: 'csv-export',
  title: 'CSV export',
  status: 'open',
  response: '',
  votes: 3,
  comments: 0,
  voted: false,
  author: { id: 2, name: 'Lan' },
  createdAt: '2026-01-01T00:00:00Z',
}

function renderTriage() {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
      if (url === '/api/me') {
        return json({
          user: { id: 9, email: 'boss@acme.com', name: 'Boss', isAdmin: true, notify: true },
          siteName: 'Acme',
          site: { siteName: 'Acme', privateBoard: false, categories: [] },
        })
      }
      if (url.startsWith('/api/admin/triage')) {
        const bucket = new URL(url, 'http://test').searchParams.get('bucket')
        return json(bucket === 'ready' ? { count: 1, posts: [post] } : { count: 0, posts: [] })
      }
      if (url === '/api/posts/1') return json(post)
      if (url === '/api/posts/1/comments') return json({ comments: [] })
      throw new Error(`unexpected ${url}`)
    }),
  )
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <Suspense fallback={<p>loading</p>}>
        <TriagePage />
      </Suspense>
    </QueryClientProvider>,
  )
}

describe('Triage drawer', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('does not discard an edited official response on Escape', async () => {
    renderTriage()

    fireEvent.click(await screen.findByRole('button', { name: /CSV export/ }))
    const response = (await screen.findByLabelText('Official response (optional)')) as HTMLTextAreaElement
    fireEvent.change(response, { target: { value: 'Working on it.' } })

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(screen.getByRole('dialog', { name: 'Idea detail' })).toBeTruthy()
    expect(await screen.findByRole('alert', { name: 'You have unsaved changes.' })).toBeTruthy()

    // Second Escape dismisses only the discard banner, keeping edits intact.
    fireEvent.keyDown(document, { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('alert', { name: 'You have unsaved changes.' })).toBeNull())
    expect(screen.getByRole('dialog', { name: 'Idea detail' })).toBeTruthy()

    // Trigger again and explicitly discard to close.
    fireEvent.keyDown(document, { key: 'Escape' })
    fireEvent.click(await screen.findByRole('button', { name: 'Discard' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })
})
