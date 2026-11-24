import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { Suspense } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { toggleVoted } from './api/queries'
import { Linkify } from './components/text'
import { getReturnLink, rememberReturnPath, safeRedirect } from './router'
import { validateBoardSearch } from './routes/index'
import { parsePostId } from './routes/p.$postId'
import { RoadmapPage, moveTargets } from './routes/roadmap'
import { signInTitle } from './routes/signin'

describe('toggleVoted (optimistic vote math)', () => {
  it('increments when adding a vote and decrements when removing it', () => {
    const start = { voted: false, votes: 17 }
    const added = toggleVoted(start)
    expect(added).toEqual({ voted: true, votes: 18 })
    expect(toggleVoted(added)).toEqual(start)
  })
})

describe('validateBoardSearch', () => {
  it('keeps only valid sort, status and non-empty query', () => {
    expect(validateBoardSearch({})).toEqual({})
    expect(validateBoardSearch({ sort: 'new', status: 'planned', q: '  csv ' })).toEqual({
      sort: 'new',
      status: 'planned',
      q: 'csv',
    })
    expect(validateBoardSearch({ sort: 'bogus', status: 'nope', q: '   ' })).toEqual({})
  })
})

describe('parsePostId', () => {
  it('parses the numeric prefix of /{id}-{slug}', () => {
    expect(parsePostId('42-dark-mode')).toBe(42)
    expect(parsePostId('7')).toBe(7)
    expect(() => parsePostId('not-a-number')).toThrow()
    expect(() => parsePostId('0')).toThrow()
  })
})

describe('Linkify', () => {
  it('turns plain URLs into safe external links without interpreting HTML', () => {
    render(<Linkify text="See https://example.com/docs, and <script>alert(1)</script>." />)
    const link = screen.getByRole('link', { name: 'https://example.com/docs' })
    expect(link.getAttribute('href')).toBe('https://example.com/docs')
    expect(link.getAttribute('rel')).toContain('noopener')
    expect(screen.getByText(/<script>alert\(1\)<\/script>/)).toBeTruthy()
  })
})

describe('moveTargets', () => {
  it('offers every roadmap column except the one the card sits in', () => {
    expect(moveTargets('planned')).toEqual(['in_progress', 'done'])
    expect(moveTargets('in_progress')).toEqual(['planned', 'done'])
    expect(moveTargets('done')).toEqual(['planned', 'in_progress'])
    expect(moveTargets('open')).toEqual(['planned', 'in_progress', 'done'])
  })
})

describe('signInTitle', () => {
  it('names the action the visitor was blocked on, and stays generic otherwise', () => {
    expect(signInTitle('idea')).toBe('Sign in to share your idea')
    expect(signInTitle('vote')).toBe('Sign in to vote')
    expect(signInTitle('comment')).toBe('Sign in to leave a comment')
    expect(signInTitle(undefined)).toBe('Sign in')
    expect(signInTitle('bogus')).toBe('Sign in')
  })
})

describe('getReturnLink', () => {
  it('defaults to the board, then follows the last list page visited', () => {
    expect(getReturnLink()).toEqual({ href: '/', label: 'All ideas' })
    rememberReturnPath('/roadmap')
    expect(getReturnLink()).toEqual({ href: '/roadmap', label: 'Roadmap' })
    rememberReturnPath('/p/42-dark-mode') // a detail page keeps the previous target
    expect(getReturnLink()).toEqual({ href: '/roadmap', label: 'Roadmap' })
    rememberReturnPath('/')
    expect(getReturnLink()).toEqual({ href: '/', label: 'All ideas' })
  })
})

describe('safeRedirect', () => {
  it('allows only same-site non-API relative paths', () => {
    expect(safeRedirect('/new')).toBe('/new')
    expect(safeRedirect('/p/42-dark-mode')).toBe('/p/42-dark-mode')
    expect(safeRedirect('//evil.com')).toBeUndefined()
    expect(safeRedirect('/\\evil.com')).toBeUndefined()
    expect(safeRedirect('/api/auth/logout')).toBeUndefined()
    expect(safeRedirect('https://evil.com')).toBeUndefined()
  })
})

describe('roadmap move (admin)', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('moves a card to another column and keeps the stored official response', async () => {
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
    let putBody: unknown
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') return json({ user: { id: 9, email: 'a@b.co', name: 'Admin', isAdmin: true }, siteName: 'Acme' })
        if (url === '/api/roadmap') return json({ planned: [post], inProgress: [], done: [] })
        if (url === '/api/posts/1/status' && init?.method === 'PUT') {
          putBody = JSON.parse(String(init.body))
          return json({ ...post, status: 'done' })
        }
        if (url === '/api/posts/1') return json(post)
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <RoadmapPage />
        </Suspense>
      </QueryClientProvider>,
    )

    fireEvent.click(await screen.findByText('Move'))
    const response = (await screen.findByLabelText('Official response (optional)')) as HTMLTextAreaElement
    await waitFor(() => expect(response.value).toBe('On the Q1 list.'))

    fireEvent.click(screen.getByRole('button', { name: 'Done' }))
    await waitFor(() => expect(putBody).toEqual({ status: 'done', response: 'On the Q1 list.' }))
  })
})
