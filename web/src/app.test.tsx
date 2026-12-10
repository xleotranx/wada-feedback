import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { StrictMode, Suspense, type ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { toggleVoted } from './api/queries'
import { App } from './App'
import { AdminActions } from './components/AdminActions'
import { ImageGallery } from './components/ImageGallery'
import { PendingVote } from './components/PendingVote'
import { SignInModalHost, openSignInModal } from './components/SignInModal'
import { ToastHost } from './components/Toast'
import { VoteButton } from './components/VoteButton'
import { Linkify } from './components/text'
import { errorText, getLang, setLang, t } from './i18n'
import { getReturnLink, rememberReturnPath, safeRedirect } from './router'
import { validateBoardSearch } from './routes/index'
import { RoadmapPage, columnLink, moveTargets } from './routes/roadmap'
import { AdminPage } from './routes/admin'
import { ChangelogPage } from './routes/changelog'
import { NewIdea } from './routes/new'
import { NotificationsPage } from './routes/notifications'
import { PostDetail, parsePostId } from './routes/p.$postId'
import { Settings } from './routes/settings'
import { CheckInbox } from './routes/signin_.check'
import { signInTitle } from './routes/signin'
import { TriagePage } from './routes/triage'
import { Unsubscribed } from './routes/unsubscribed'
import { getThemePreference, setThemePreference } from './theme'

describe('toggleVoted (optimistic vote math)', () => {
  it('increments when adding a vote and decrements when removing it', () => {
    const start = { voted: false, votes: 17 }
    const added = toggleVoted(start)
    expect(added).toEqual({ voted: true, votes: 18 })
    expect(toggleVoted(added)).toEqual(start)
  })
})

describe('validateBoardSearch', () => {
  it('keeps a valid sort, any status slug, a known stage, and non-empty filters', () => {
    expect(validateBoardSearch({})).toEqual({})
    expect(
      validateBoardSearch({ sort: 'new', status: 'next-quarter', statusKind: 'planned', category: 'bug', q: '  csv ' }),
    ).toEqual({
      sort: 'new',
      status: 'next-quarter',
      statusKind: 'planned',
      category: 'bug',
      q: 'csv',
    })
    expect(validateBoardSearch({ sort: 'bogus', status: '  ', statusKind: 'bogus', q: '   ' })).toEqual({})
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
    expect(moveTargets('planned').map((s) => s.slug)).toEqual(['in_progress', 'done'])
    expect(moveTargets('in_progress').map((s) => s.slug)).toEqual(['planned', 'done'])
    expect(moveTargets('done').map((s) => s.slug)).toEqual(['planned', 'in_progress'])
    expect(moveTargets('open').map((s) => s.slug)).toEqual(['planned', 'in_progress', 'done'])
  })
})

describe('columnLink', () => {
  it('sends each column to its full list on the board', () => {
    expect(columnLink('planned')).toBe('/?statusKind=planned')
    expect(columnLink('in_progress')).toBe('/?statusKind=in_progress')
    // Shipped ideas read newest-first on the board too.
    expect(columnLink('done')).toBe('/?statusKind=done&sort=new')
  })
})

describe('signInTitle', () => {
  it('names the action the visitor was blocked on, and stays generic otherwise', () => {
    expect(signInTitle('idea')).toBe('signin.intentIdea')
    expect(signInTitle('vote')).toBe('signin.intentVote')
    expect(signInTitle('comment')).toBe('signin.intentComment')
    expect(signInTitle(undefined)).toBe('signin.intentDefault')
    expect(signInTitle('bogus')).toBe('signin.intentDefault')
  })
})

describe('i18n', () => {
  afterEach(() => {
    setLang('en')
    localStorage.removeItem('lang')
  })

  it('switches language, interpolates, and translates API error codes', () => {
    expect(getLang()).toBe('en')
    expect(t('comments.other', { n: 3 })).toBe('3 comments')
    // "$&" in a user value must not be treated as a replacement pattern.
    expect(t('post.team', { site: 'R&D $&' })).toBe('R&D $& team')
    // A value that looks like another placeholder stays literal.
    expect(t('adminConsole.statusDeleteConfirm', { name: 'Next {n}', n: 2 })).toBe(
      'Delete status "Next {n}"? 2 ideas using it will move to:',
    )
    setLang('vi')
    expect(getLang()).toBe('vi')
    expect(t('comments.other', { n: 3 })).toBe('3 bình luận')
    expect(errorText('post_closed')).toBe('Ý tưởng này đã đóng nên không thể bình chọn hay bình luận.')
    expect(errorText('some_new_code', 'Server said no.')).toBe('Server said no.')
    expect(errorText('invalid_import', 'The ideas CSV needs a title column.')).toBe('The ideas CSV needs a title column.')
    expect(document.documentElement.lang).toBe('vi')
  })
})

describe('getReturnLink', () => {
  it('defaults to the board, then follows the last list page visited', () => {
    expect(getReturnLink()).toEqual({ href: '/', label: 'All ideas' })
    rememberReturnPath('/roadmap')
    expect(getReturnLink()).toEqual({ href: '/roadmap', label: 'Roadmap' })
    rememberReturnPath('/p/42-dark-mode') // a detail page keeps the previous target
    expect(getReturnLink()).toEqual({ href: '/roadmap', label: 'Roadmap' })
    rememberReturnPath('/changelog')
    expect(getReturnLink()).toEqual({ href: '/changelog', label: "What's new" })
    rememberReturnPath('/notifications')
    expect(getReturnLink()).toEqual({ href: '/notifications', label: 'Notifications' })
    rememberReturnPath('/', '?status=planned&q=csv')
    expect(getReturnLink()).toEqual({ href: '/?status=planned&q=csv', label: 'All ideas' })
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
    expect(safeRedirect('/foo\\bar')).toBeUndefined()
    // Browsers drop tabs/newlines, turning "/\t/evil.com" into "//evil.com".
    expect(safeRedirect('/\t/evil.com')).toBeUndefined()
    expect(safeRedirect('/\n/evil.com')).toBeUndefined()
    expect(safeRedirect('/\r/evil.com')).toBeUndefined()
    expect(safeRedirect('/\u0000evil')).toBeUndefined()
    expect(safeRedirect('/api/auth/logout')).toBeUndefined()
    expect(safeRedirect('https://evil.com')).toBeUndefined()
    expect(safeRedirect('javascript:alert(1)')).toBeUndefined()
  })
})

describe('unsubscribed', () => {
  afterEach(() => {
    cleanup()
    window.history.pushState({}, '', '/')
  })

  it('asks first, then only confirms after the POST succeeds', async () => {
    window.history.pushState({}, '', '/unsubscribed')
    const first = render(<Unsubscribed />)
    expect(screen.getByText('That unsubscribe link is not valid.')).toBeTruthy()
    first.unmount()

    const fetchMock = vi.fn(
      async () =>
        new Response(JSON.stringify({ ok: true }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
    )
    vi.stubGlobal('fetch', fetchMock)
    window.history.pushState({}, '', '/unsubscribed#u=7&token=abc')
    render(<Unsubscribed />)
    expect(screen.getByText('Unsubscribe from update emails?')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Unsubscribe' }))
    expect(await screen.findByText("You're unsubscribed.")).toBeTruthy()
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/unsubscribe',
      expect.objectContaining({ method: 'POST' }),
    )
    vi.unstubAllGlobals()
  })
})

describe('check inbox', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    window.history.pushState({}, '', '/')
  })

  it('keeps the destination and intent when the visitor changes email', () => {
    window.history.pushState(
      {},
      '',
      '/signin/check?email=lan%40example.com&redirect=%2Fp%2F42-dark-mode&intent=comment',
    )
    render(
      <QueryClientProvider client={new QueryClient()}>
        <CheckInbox />
      </QueryClientProvider>,
    )
    expect(screen.getByLabelText('Or enter the 6-digit code from the email')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Resend in 60s' })).toBeTruthy()
    const link = screen.getByRole('link', { name: 'Use a different email' })
    const params = new URLSearchParams(link.getAttribute('href')?.split('?')[1] ?? '')
    expect(params.get('email')).toBe('lan@example.com')
    expect(params.get('redirect')).toBe('/p/42-dark-mode')
    expect(params.get('intent')).toBe('comment')
  })

  it('keeps the draft destination when verification from an email link fails', async () => {
    window.history.pushState({}, '', '/signin/check#token=expired&redirect=%2Fnew%3Fresume%3D1')
    vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', { status: 400 })))
    render(<CheckInbox />)
    const link = await screen.findByRole('link', { name: 'Email me a sign-in link' })
    expect(link.getAttribute('href')).toBe('/signin?redirect=%2Fnew%3Fresume%3D1&intent=idea')
    expect(window.location.hash).toBe('')
  })
})

describe('session expiry', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    window.history.pushState({}, '', '/')
  })

  it('offers a way back to sign in when the session is gone', async () => {
    window.history.pushState({}, '', '/settings')
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (url === '/api/me') {
          return new Response(
            JSON.stringify({ error: { code: 'unauthorized', message: 'Please sign in.' } }),
            { status: 401 },
          )
        }
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <App />
      </QueryClientProvider>,
    )

    expect(await screen.findByText('Please sign in first.')).toBeTruthy()
    expect(screen.getByText('Your session has expired. Sign in again to continue.')).toBeTruthy()
    const main = screen.getByRole('main')
    expect(within(main).getByRole('link', { name: 'Sign in' }).getAttribute('href')).toBe(
      '/signin?redirect=%2Fsettings',
    )
  })
})

describe('changelog', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('shows a published update with its release note and date', async () => {
    const post = {
      id: 4,
      slug: 'csv-export',
      title: 'CSV export',
      status: 'done',
      response: 'Shipped in v1.2.',
      votes: 2,
      comments: 0,
      voted: false,
      author: { id: 1, name: 'Lan' },
      createdAt: '2026-01-01T00:00:00Z',
      changelogPublishedAt: '2026-02-03T00:00:00Z',
    }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (url === '/api/changelog') return new Response(JSON.stringify({ posts: [post] }), { status: 200 })
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <ChangelogPage />
        </Suspense>
      </QueryClientProvider>,
    )

    expect(await screen.findByRole('heading', { name: 'CSV export' })).toBeTruthy()
    expect(screen.getByRole('link', { name: 'CSV export' })).toBeTruthy()
    expect(screen.getByText('Shipped in v1.2.')).toBeTruthy()
    expect(screen.getByText(/2026/)).toBeTruthy()
  })

  it('invites the reader in when nothing has shipped yet', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (url === '/api/changelog') return new Response(JSON.stringify({ posts: [] }), { status: 200 })
        if (url === '/api/me') return new Response(JSON.stringify({ user: null }), { status: 200 })
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <ChangelogPage />
        </Suspense>
      </QueryClientProvider>,
    )

    expect(await screen.findByText('Nothing shipped yet.')).toBeTruthy()
    expect(screen.getByText(/first update will show up here/)).toBeTruthy()
    // Points to what is being built, since nothing is shipped yet.
    expect(screen.getByRole('link', { name: 'See the roadmap' })).toBeTruthy()
  })
})

describe('notifications', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('lists updates and marks them read when opened', async () => {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
      if (url === '/api/me') return json({ user: { id: 1, email: 'lan@example.com', name: 'Lan' }, siteName: 'Acme' })
      if (url === '/api/notifications')
        return json({
          unread: 2,
          notifications: [
            {
              id: 2,
              kind: 'comment',
              postId: 9,
              postSlug: 'dark-mode',
              postTitle: 'Dark mode',
              commentAuthor: 'Minh',
              commentBody: 'Please add this.',
              read: false,
              createdAt: '2026-02-03T00:00:00Z',
            },
            {
              id: 1,
              kind: 'status',
              status: 'done',
              postId: 4,
              postSlug: 'csv-export',
              postTitle: 'CSV export',
              read: false,
              createdAt: '2026-02-02T00:00:00Z',
            },
            {
              id: 3,
              kind: 'status',
              postId: 5,
              postSlug: 'receipt-export',
              postTitle: 'Receipt export',
              read: true,
              createdAt: '2026-02-01T00:00:00Z',
            },
          ],
        })
      if (url === '/api/notifications/read' && init?.method === 'POST') return json({ unread: 0 })
      throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
    })
    vi.stubGlobal('fetch', fetchMock)

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <NotificationsPage />
        </Suspense>
      </QueryClientProvider>,
    )

    expect(await screen.findByRole('heading', { name: 'Notifications' })).toBeTruthy()
    expect(screen.getByText('CSV export')).toBeTruthy()
    expect(screen.getByText('Dark mode')).toBeTruthy()
    expect(screen.getByText('New official response')).toBeTruthy()
    expect(screen.getByText('Minh')).toBeTruthy()
    expect(screen.getAllByText('Unread')).toHaveLength(2)
    fireEvent.click(screen.getByRole('button', { name: 'Mark all read' }))
    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        '/api/notifications/read',
        expect.objectContaining({ method: 'POST' }),
      ),
    )
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Mark all read' })).toBeNull())
  })

  it('warns when the inbox is truncated', async () => {
    const notifications = Array.from({ length: 50 }, (_, i) => ({
      id: i + 1,
      kind: 'status' as const,
      status: 'done' as const,
      postId: 4,
      postSlug: 'csv-export',
      postTitle: `Update ${i + 1}`,
      read: true,
      createdAt: '2026-02-03T00:00:00Z',
    }))
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (url === '/api/me')
          return new Response(JSON.stringify({ user: { id: 1, email: 'lan@example.com' } }), { status: 200 })
        if (url === '/api/notifications')
          return new Response(JSON.stringify({ unread: 0, notifications, next: '49' }), { status: 200 })
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <NotificationsPage />
        </Suspense>
      </QueryClientProvider>,
    )

    expect(await screen.findByRole('button', { name: 'Load more' })).toBeTruthy()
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
          return json({ ...post, status: 'done', notified: 1, failed: 0 })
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
    // Moving emails voters, so the first click asks and the second sends.
    fireEvent.click(await screen.findByRole('button', { name: 'Move to Done' }))
    await waitFor(() => expect(putBody).toEqual({ status: 'done', response: 'On the Q1 list.' }))
  })
})

describe('roadmap states', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  const post = (over: Record<string, unknown> = {}) => ({
    id: 1,
    slug: 'csv-export',
    title: 'CSV export',
    status: 'planned',
    votes: 3,
    comments: 0,
    voted: false,
    author: { id: 2, name: 'Lan' },
    createdAt: '2026-01-01T00:00:00Z',
    ...over,
  })

  const user = { id: 9, email: 'a@b.co', name: 'Admin', isAdmin: true }

  function stubRoadmap(roadmap: unknown) {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') return json({ user, siteName: 'Acme' })
        if (url === '/api/roadmap') return json(roadmap)
        throw new Error(`unexpected ${url}`)
      }),
    )
  }

  function renderRoadmap(extra?: ReactNode) {
    return render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <RoadmapPage />
        </Suspense>
        {extra}
      </QueryClientProvider>,
    )
  }

  it('turns an empty roadmap into one first-run message with a way to start', async () => {
    stubRoadmap({ planned: [], inProgress: [], done: [] })
    renderRoadmap()
    expect(await screen.findByText('Nothing on the roadmap yet.')).toBeTruthy()
    expect(screen.getByRole('link', { name: /Share an idea/ }).getAttribute('href')).toBe('/new')
  })

  it('links the short done column to the full shipped history on the board', async () => {
    stubRoadmap({ planned: [], inProgress: [], done: [post({ status: 'done' })] })
    renderRoadmap()
    const link = await screen.findByRole('link', { name: 'All shipped ideas' })
    expect(link.getAttribute('href')).toBe('/?statusKind=done&sort=new')
  })

  it('tells the admin when the notification emails could not be sent', async () => {
    const p = post()
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') return json({ user, siteName: 'Acme' })
        if (url === '/api/roadmap') return json({ planned: [p], inProgress: [], done: [] })
        if (url === '/api/posts/1') return json(p)
        if (url === '/api/posts/1/status' && init?.method === 'PUT') {
          return json({ ...p, status: 'done', notified: 0, failed: 2 })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )
    renderRoadmap(<ToastHost />)
    fireEvent.click(await screen.findByText('Move'))
    await screen.findByLabelText('Official response (optional)')
    fireEvent.click(screen.getByRole('button', { name: 'Done' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Move to Done' }))
    expect(await screen.findByText(/could not be sent/)).toBeTruthy()
  })
})

describe('Settings page', () => {
  let patched: unknown

  function stubSettings() {
    patched = undefined
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          if (init?.method === 'PATCH') patched = JSON.parse(String(init.body))
          return json({
            user: { id: 9, email: 'lan@example.com', name: 'Lan', isAdmin: true, notify: true },
            siteName: 'Acme',
          })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )
  }

  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    setThemePreference('system')
    setLang('en')
  })

  it('switches appearance between System, Light, and Dark and links to user activity on the board', async () => {
    stubSettings()

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <Settings />
        </Suspense>
      </QueryClientProvider>,
    )

    // Profile + Admin badge + workspace shortcut + board activity link render.
    expect(await screen.findByText('Admin')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Manage workspace' }).getAttribute('href')).toBe('/admin/settings')
    expect(screen.getByRole('link', { name: 'View on the board' }).getAttribute('href')).toBe('/?mine=1')

    // Save stays off until the form actually differs from the account.
    const saveButton = screen.getByRole('button', { name: 'Save changes' }) as HTMLButtonElement
    expect(saveButton.disabled).toBe(true)
    fireEvent.change(screen.getByLabelText('Display name'), { target: { value: 'Lan Pham' } })
    expect(saveButton.disabled).toBe(false)
    expect(screen.getByText('You have unsaved changes.')).toBeTruthy()

    // Appearance selector updates dataset.theme and resets to system.
    fireEvent.click(screen.getByRole('radio', { name: 'Dark' }))
    expect(getThemePreference()).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')

    fireEvent.click(screen.getByRole('radio', { name: 'System' }))
    expect(getThemePreference()).toBe('system')
    expect(document.documentElement.dataset.theme).toBeUndefined()

    // Language switch re-renders the page in Vietnamese, and stores it on the account.
    fireEvent.click(screen.getByRole('radio', { name: 'Tiếng Việt' }))
    expect(await screen.findByText('Cài đặt')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Xem trên bảng ý tưởng' }).getAttribute('href')).toBe('/?mine=1')
    await waitFor(() => expect(patched).toEqual({ lang: 'vi' }))
  })

  it('ignores whitespace-only edits that the server normalizes away', async () => {
    const user = { id: 9, email: 'lan@example.com', name: 'Lan Pham', isAdmin: false, notify: true }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') return json({ user, siteName: 'Acme' })
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <Settings />
        </Suspense>
      </QueryClientProvider>,
    )

    fireEvent.change(await screen.findByLabelText('Display name'), { target: { value: 'Lan   Pham ' } })
    const save = screen.getByRole('button', { name: 'Save changes' }) as HTMLButtonElement
    expect(save.disabled).toBe(true)
    expect(screen.queryByText('You have unsaved changes.')).toBeNull()
  })
})

describe('ImageGallery', () => {
  afterEach(() => cleanup())

  it('opens and closes a lightbox preview for attached images', () => {
    render(
      <ImageGallery
        attachments={[
          { id: 11, url: '/api/attachments/11', mime: 'image/png', width: 400, height: 300, size: 1024 },
        ]}
      />,
    )
    const openBtn = screen.getByRole('button', { name: 'View image 1' })
    fireEvent.click(openBtn)
    expect(screen.getByRole('dialog', { name: 'Image preview' })).toBeTruthy()
    fireEvent.keyDown(window, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(document.activeElement).toBe(openBtn)
  })

  it('stops Escape from reaching the page behind the preview', () => {
    const onPageKeyDown = vi.fn()
    document.addEventListener('keydown', onPageKeyDown)
    render(
      <ImageGallery
        attachments={[
          { id: 11, url: '/api/attachments/11', mime: 'image/png', width: 400, height: 300, size: 1024 },
        ]}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: 'View image 1' }))
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(onPageKeyDown).not.toHaveBeenCalled()
    expect(screen.queryByRole('dialog')).toBeNull()
    document.removeEventListener('keydown', onPageKeyDown)
  })
})

describe('AdminPage', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    window.history.pushState({}, '', '/')
  })

  it('loads workspace settings, categories, and team and saves updated copy', async () => {
    let savedSettings: Record<string, unknown> | undefined
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: { id: 1, email: 'boss@acme.com', name: 'Boss', isAdmin: true, notify: true },
            siteName: 'Acme',
            site: {
              siteName: 'Acme',
              privateBoard: false,
              categories: [{ id: 1, slug: 'idea', name: 'Idea', position: 0 }],
            },
          })
        }
        if (url === '/api/admin/settings') {
          if (init?.method === 'PUT') {
            savedSettings = JSON.parse(String(init.body)) as Record<string, unknown>
            // Like the server: a partial update returns the whole settings object.
            return json({
              siteName: 'Acme', heroLead: '', webhookUrl: '', notifyAdminsNewPost: true, privateBoard: false,
              allowedDomains: '', embedOrigins: '', weeklyDigest: false, accentColor: '', logoUrl: '',
              ...savedSettings,
              heroTitle: String(savedSettings.heroTitle ?? '').trim(),
              webhookSecretSet: false,
              plan: 'free',
              adminLimit: 3,
              upgradeUrl: 'https://example.test/upgrade',
            })
          }
          return json({
            siteName: 'Acme',
            heroTitle: '',
            heroLead: '',
            webhookUrl: '',
            webhookSecretSet: false,
            notifyAdminsNewPost: true,
            privateBoard: false,
            allowedDomains: '',
            embedOrigins: '',
            weeklyDigest: false,
            accentColor: '',
            logoUrl: '',
            plan: 'free',
            adminLimit: 3,
            upgradeUrl: 'https://example.test/upgrade',
          })
        }
        if (url === '/api/admin/users') {
          return json({
            users: [
              { id: 1, email: 'boss@acme.com', name: 'Boss', isAdmin: true, createdAt: '2026-01-01T00:00:00Z' },
              { id: 2, email: 'ops@acme.com', name: 'Ops', isAdmin: true, createdAt: '2026-01-02T00:00:00Z' },
              { id: 3, email: 'sam@acme.com', name: 'Sam', isAdmin: true, createdAt: '2026-01-03T00:00:00Z' },
              { id: 4, email: 'mem@acme.com', name: 'Mem', isAdmin: false, createdAt: '2026-01-04T00:00:00Z' },
            ],
          })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    const view = render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <AdminPage />
        </Suspense>
      </QueryClientProvider>,
    )

    const scope = within(view.container)
    const headingInput = await scope.findByLabelText('Board heading')
    const saveButton = scope.getByRole('button', { name: 'Save Branding' }) as HTMLButtonElement
    expect(saveButton.disabled).toBe(true)
    expect(scope.getByText('Free plan')).toBeTruthy()
    expect(scope.getByText(/3 of 3 admin seats used/)).toBeTruthy()
    expect(scope.getByRole('link', { name: 'Upgrade' }).getAttribute('href')).toBe('https://example.test/upgrade')
    fireEvent.click(scope.getByRole('button', { name: 'Add an admin' }))
    fireEvent.change(scope.getByLabelText('Find a member'), { target: { value: 'mem' } })
    expect((scope.getByRole('button', { name: 'Make admin' }) as HTMLButtonElement).disabled).toBe(true)
    expect(scope.getByText('All admin seats are used. Upgrade to add more.')).toBeTruthy()
    fireEvent.change(headingInput, { target: { value: ' Clinic Feedback ' } })
    expect(saveButton.disabled).toBe(false)
    expect(scope.getByText('Unsaved changes in this section.')).toBeTruthy()
    // Only the edited card's fields are sent.
    fireEvent.click(saveButton)
    await waitFor(() => expect((savedSettings as { heroTitle?: string })?.heroTitle).toBe(' Clinic Feedback '))
    expect(savedSettings).not.toHaveProperty('privateBoard')
    expect(savedSettings).not.toHaveProperty('webhookUrl')
    await waitFor(() => expect(scope.queryByText('Unsaved changes in this section.')).toBeNull())
    fireEvent.click(scope.getByRole('tab', { name: 'Sharing & Access' }))
    expect(scope.getByText(/widget\.js/)).toBeTruthy()
  })

  it('renames a status and moves ideas when deleting another', async () => {
    let renamed: Record<string, unknown> | undefined
    let deleted: Record<string, unknown> | undefined
    const statuses = [
      { slug: 'open', name: '', kind: 'open', position: 0, postCount: 2 },
      { slug: 'planned', name: '', kind: 'planned', position: 0, postCount: 0 },
      { slug: 'next-quarter', name: 'Q1', kind: 'planned', position: 1, postCount: 3 },
    ]
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: { id: 1, email: 'boss@acme.com', name: 'Boss', isAdmin: true, notify: true },
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [], statuses },
          })
        }
        if (url === '/api/admin/settings') {
          return json({
            siteName: 'Acme', heroTitle: '', heroLead: '', webhookUrl: '', webhookSecretSet: false,
            notifyAdminsNewPost: true, privateBoard: false, allowedDomains: '', embedOrigins: '',
          })
        }
        if (url === '/api/admin/users') return json({ users: [] })
        if (url === '/api/admin/statuses/open' && init?.method === 'PATCH') {
          renamed = JSON.parse(String(init.body)) as Record<string, unknown>
          return json({ ...statuses[0], name: renamed.name })
        }
        if (url === '/api/admin/statuses/next-quarter' && init?.method === 'DELETE') {
          deleted = JSON.parse(String(init.body)) as Record<string, unknown>
          return new Response(undefined, { status: 204 })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    const view = render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <AdminPage />
        </Suspense>
      </QueryClientProvider>,
    )
    const scope = within(view.container)

    const openInput = (await scope.findByLabelText('Open')) as HTMLInputElement
    fireEvent.change(openInput, { target: { value: 'New idea' } })
    const openRow = openInput.parentElement!.parentElement as HTMLElement
    fireEvent.click(within(openRow).getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(renamed).toEqual({ name: 'New idea' }))

    const q1Input = scope.getByLabelText('Q1') as HTMLInputElement
    const q1Row = q1Input.parentElement!.parentElement as HTMLElement
    fireEvent.click(within(q1Row).getByRole('button', { name: 'Delete' }))
    const moveTo = within(q1Row).getByLabelText('Move ideas to') as HTMLSelectElement
    expect(moveTo.value).toBe('planned')
    fireEvent.click(within(q1Row).getByRole('button', { name: 'Yes, delete' }))
    await waitFor(() => expect(deleted).toEqual({ moveTo: 'planned' }))
  })

  it('previews and imports ideas from a CSV', async () => {
    let previewBody: Record<string, unknown> | undefined
    let importBody: Record<string, unknown> | undefined
    const csv = 'title,status\nDark mode,planned\n'
    const statuses = [
      { slug: 'open', name: '', kind: 'open', position: 0, postCount: 0 },
      { slug: 'planned', name: '', kind: 'planned', position: 0, postCount: 0 },
    ]
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: { id: 1, email: 'boss@acme.com', name: 'Boss', isAdmin: true, notify: true },
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [], statuses },
          })
        }
        if (url === '/api/admin/settings') {
          return json({
            siteName: 'Acme', heroTitle: '', heroLead: '', webhookUrl: '', webhookSecretSet: false,
            notifyAdminsNewPost: true, privateBoard: false, allowedDomains: '', embedOrigins: '',
          })
        }
        if (url === '/api/admin/users') return json({ users: [] })
        if (url === '/api/admin/import/preview' && init?.method === 'POST') {
          previewBody = JSON.parse(String(init.body)) as Record<string, unknown>
          return json({
            ideas: 1, comments: 1, skipped: 0, statusCounts: { planned: 1 },
            newCategories: ['Design'], errors: [],
          })
        }
        if (url === '/api/admin/import' && init?.method === 'POST') {
          importBody = JSON.parse(String(init.body)) as Record<string, unknown>
          return json({
            ideas: 1, comments: 1, skipped: 0, statusCounts: { planned: 1 },
            categoriesCreated: 1, usersCreated: 0,
          })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    const view = render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <AdminPage />
        </Suspense>
      </QueryClientProvider>,
    )
    const scope = within(view.container)

    fireEvent.click(await scope.findByRole('tab', { name: 'Integrations & Data' }))
    const input = (await scope.findByLabelText('Ideas CSV (required)')) as HTMLInputElement
    const file = new File([csv], 'ideas.csv', { type: 'text/csv' })
    Object.defineProperty(file, 'text', { value: () => Promise.resolve(csv) })
    fireEvent.change(input, { target: { files: [file] } })

    const previewButton = scope.getByRole('button', { name: 'Preview import' }) as HTMLButtonElement
    await waitFor(() => expect(previewButton.disabled).toBe(false))
    fireEvent.click(previewButton)
    await waitFor(() => expect(previewBody?.ideas).toBe(csv))
    expect(scope.getByText('Ready: 1 ideas, 1 comments.')).toBeTruthy()
    expect(scope.getByText(/New topics: Design/)).toBeTruthy()

    fireEvent.click(scope.getByRole('button', { name: 'Import now' }))
    await waitFor(() => expect(importBody?.ideas).toBe(csv))
    expect(await scope.findByText('Imported 1 ideas and 1 comments.')).toBeTruthy()
  })
})

describe('TriagePage', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('publishes the changelog in the same save as Done', async () => {
    const post = {
      id: 1,
      slug: 'csv-export',
      title: 'CSV export',
      status: 'done',
      response: 'Shipped in v1.2.',
      votes: 3,
      comments: 0,
      voted: false,
      author: { id: 2, name: 'Lan' },
      createdAt: '2026-01-01T00:00:00Z',
    }
    let putBody: Record<string, unknown> | undefined
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me')
          return json({
            user: { id: 9, email: 'boss@acme.com', name: 'Boss', isAdmin: true, notify: true },
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [] },
          })
        if (url.startsWith('/api/admin/triage')) {
          const data = {
            new: { count: 0, posts: [] },
            needsReply: { count: 0, posts: [] },
            stale: { count: 0, posts: [] },
            ready: { count: 51, posts: [post], next: 'ready:0:1' },
          }
          const bucket = new URL(url, 'http://test').searchParams.get('bucket')
          return json(bucket ? data[bucket as keyof typeof data] : data)
        }
        if (url === '/api/posts/1') return json(post)
        if (url === '/api/posts/1/comments') return json({ comments: [] })
        if (url === '/api/posts/1/status' && init?.method === 'PUT') {
          putBody = JSON.parse(String(init.body)) as Record<string, unknown>
          return json({ ...post, notified: 2, failed: 0, changelogPublished: true })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    const view = render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <TriagePage />
        </Suspense>
      </QueryClientProvider>,
    )
    const scope = within(view.container)

    expect(await scope.findByRole('heading', { name: 'Triage' })).toBeTruthy()
    const readyTab = scope.getByRole('button', { name: /Ready to announce/ })
    expect(readyTab.getAttribute('aria-pressed')).toBe('true')
    expect(await scope.findByText('CSV export')).toBeTruthy()
    expect(scope.getByText('Showing 1 of 51.')).toBeTruthy()
    expect(scope.getByRole('button', { name: 'Load more' })).toBeTruthy()

    fireEvent.click(scope.getByRole('button', { name: /CSV export/ }))
    const publish = (await scope.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(publish.checked).toBe(true)
    fireEvent.click(scope.getByRole('button', { name: 'Save and notify' }))

    await waitFor(() =>
      expect(putBody).toEqual({
        status: 'done',
        response: 'Shipped in v1.2.',
        categoryId: null,
        publishChangelog: true,
      }),
    )
  })

  it('keeps the panel on the saved idea instead of advancing', async () => {
    const first = {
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
    const second = { ...first, id: 2, slug: 'dark-mode', title: 'Dark mode' }
    let saved = false
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me')
          return json({
            user: { id: 9, email: 'boss@acme.com', name: 'Boss', isAdmin: true, notify: true },
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [] },
          })
        if (url.startsWith('/api/admin/triage')) {
          const bucket = new URL(url, 'http://test').searchParams.get('bucket')
          return json(bucket === 'ready' ? { count: 2, posts: [first, second] } : { count: 0, posts: [] })
        }
        if (url === '/api/posts/1') return json(first)
        if (url === '/api/posts/2') return json(second)
        if (url === '/api/posts/1/comments' || url === '/api/posts/2/comments') return json({ comments: [] })
        if (url === '/api/posts/1/status' && init?.method === 'PUT') {
          saved = true
          return json({ ...first, notified: 0, failed: 0 })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <TriagePage />
        </Suspense>
      </QueryClientProvider>,
    )

    fireEvent.click(await screen.findByRole('button', { name: /CSV export/ }))
    const dialog = await screen.findByRole('dialog', { name: 'Idea detail' })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Save and notify' }))

    await waitFor(() => expect(saved).toBe(true))
    await waitFor(() =>
      expect(within(dialog).getByRole('button', { name: 'Save and notify' }).getAttribute('aria-busy')).toBeNull(),
    )
    expect(within(dialog).getByRole('heading', { name: 'CSV export' })).toBeTruthy()
    expect(within(dialog).queryByRole('heading', { name: 'Dark mode' })).toBeNull()
  })

  it('loads the next page from the footer', async () => {
    const first = {
      id: 1,
      slug: 'first',
      title: 'First idea',
      status: 'open',
      response: '',
      votes: 2,
      comments: 0,
      voted: false,
      author: { id: 2, name: 'Lan' },
      createdAt: '2026-01-01T00:00:00Z',
    }
    const second = { ...first, id: 2, slug: 'second', title: 'Second idea' }
    let requestedCursor = ''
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
          const params = new URL(url, 'http://test').searchParams
          if (params.get('bucket') !== 'ready') return json({ count: 0, posts: [] })
          if (params.get('cursor')) {
            requestedCursor = params.get('cursor') ?? ''
            return json({ count: 2, posts: [second] })
          }
          return json({ count: 2, posts: [first], next: 'ready:0:1' })
        }
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <TriagePage />
        </Suspense>
      </QueryClientProvider>,
    )

    expect(await screen.findByText('First idea')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Load more' }))
    expect(await screen.findByText('Second idea')).toBeTruthy()
    expect(requestedCursor).toBe('ready:0:1')
    expect(screen.getByText('Showing 2 of 2.')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull()
  })

  it('opens the drawer, locks scroll, traps focus, and closes on Escape', async () => {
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

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <TriagePage />
        </Suspense>
      </QueryClientProvider>,
    )

    const row = await screen.findByRole('button', { name: /CSV export/ })
    fireEvent.click(row)
    const close = await screen.findByRole('button', { name: 'Close idea' })
    expect(screen.getByRole('dialog', { name: 'Idea detail' })).toBeTruthy()
    expect(document.body.style.overflow).toBe('hidden')
    await waitFor(() => expect(document.activeElement).toBe(close))

    // Focus can land on the page body; the next Tab must come back into the panel.
    ;(document.activeElement as HTMLElement).blur()
    fireEvent.keyDown(document, { key: 'Tab' })
    expect(document.activeElement).toBe(close)

    fireEvent.keyDown(document, { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(document.body.style.overflow).toBe('')
    await waitFor(() => expect(document.activeElement).toBe(row))
  })
})

describe('AdminActions', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  const post = {
    id: 1,
    slug: 'csv-export',
    title: 'CSV export',
    status: 'done' as const,
    response: 'Shipped in v1.2.',
    votes: 3,
    comments: 0,
    voted: false,
    author: { id: 2, name: 'Lan' },
    createdAt: '2026-01-01T00:00:00Z',
    changelogPublishedAt: '2026-02-03T00:00:00Z',
  }

  function view(node: ReactNode) {
    return (
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        {node}
      </QueryClientProvider>
    )
  }

  it('does not re-check publish after an explicit unpublish', async () => {
    const { rerender } = render(view(<AdminActions post={post} categories={[]} defaultPublish />))
    expect(screen.queryByRole('checkbox', { name: /Publish to changelog/ })).toBeNull()

    const unpublished = { ...post, changelogPublishedAt: undefined }
    rerender(view(<AdminActions post={unpublished} categories={[]} defaultPublish />))

    const box = (await screen.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(box.checked).toBe(false)
  })

  it('leaves publish off on the post page by default', async () => {
    render(view(<AdminActions post={{ ...post, changelogPublishedAt: undefined }} categories={[]} />))
    const box = (await screen.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(box.checked).toBe(false)
  })

  it('leaves publish off when there is no response to use as a release note', async () => {
    render(
      view(
        <AdminActions
          post={{ ...post, response: '', changelogPublishedAt: undefined }}
          categories={[]}
          defaultPublish
        />,
      ),
    )
    const box = (await screen.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(box.checked).toBe(false)
  })

  it('resets publish after a publish then unpublish, not just on mount', async () => {
    const unpublished = { ...post, changelogPublishedAt: undefined }
    const { rerender } = render(view(<AdminActions post={unpublished} categories={[]} defaultPublish />))
    const first = (await screen.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(first.checked).toBe(true)

    rerender(view(<AdminActions post={post} categories={[]} defaultPublish />))
    expect(screen.queryByRole('checkbox', { name: /Publish to changelog/ })).toBeNull()

    rerender(view(<AdminActions post={unpublished} categories={[]} defaultPublish />))
    const second = (await screen.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(second.checked).toBe(false)
  })

  it('unchecks publish and omits it when the response is cleared', async () => {
    let putBody: Record<string, unknown> | undefined
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/posts/1/status' && init?.method === 'PUT') {
          putBody = JSON.parse(String(init.body)) as Record<string, unknown>
          return new Response(
            JSON.stringify({ ...post, changelogPublishedAt: undefined, notified: 0, failed: 0, changelogPublished: false }),
            { status: 200 },
          )
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    render(view(<AdminActions post={{ ...post, changelogPublishedAt: undefined }} categories={[]} defaultPublish />))
    const box = (await screen.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(box.checked).toBe(true)

    fireEvent.change(screen.getByLabelText('Official response (optional)'), { target: { value: '' } })
    await waitFor(() =>
      expect((screen.getByRole('checkbox', { name: /Publish to changelog/ }) as HTMLInputElement).checked).toBe(false),
    )

    fireEvent.click(screen.getByRole('button', { name: 'Save status' }))
    await waitFor(() => expect(putBody).toBeTruthy())
    expect(putBody).not.toHaveProperty('publishChangelog')
  })

  it('loads the decision history when opened', async () => {
    const fetchMock = vi.fn(async (url: string) => {
      if (url === '/api/posts/1/events') {
        return new Response(JSON.stringify({
          events: [
            { id: 1, kind: 'created', toStatus: 'open', toKind: 'open', actorName: 'Boss', createdAt: '2026-01-01T00:00:00Z' },
            { id: 2, kind: 'status', fromStatus: 'open', fromKind: 'open', toStatus: 'done', toKind: 'done', actorName: 'Boss', createdAt: '2026-01-02T00:00:00Z' },
          ],
          hasMore: false,
        }), { status: 200 })
      }
      throw new Error(`unexpected GET ${url}`)
    })
    vi.stubGlobal('fetch', fetchMock)

    render(view(<AdminActions post={post} categories={[]} />))
    fireEvent.click(screen.getByText('Decision history'))

    expect(await screen.findByText('Idea created')).toBeTruthy()
    expect(screen.getByText('Status: Open → Done')).toBeTruthy()
    expect(fetchMock).toHaveBeenCalled()
  })

  it('shows only the history for a merged duplicate', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ events: [], hasMore: false }), { status: 200 })))
    render(view(<AdminActions post={{ ...post, mergedInto: { id: 2, slug: 'target', title: 'Target' } }} categories={[]} />))
    expect(screen.queryByRole('button', { name: 'Save status' })).toBeNull()
    fireEvent.click(screen.getByText('Decision history'))
    expect(await screen.findByText('No history yet.')).toBeTruthy()
  })

  it('defaults publish on once Done has a response', async () => {
    render(
      view(
        <AdminActions
          post={{ ...post, status: 'planned', response: '', changelogPublishedAt: undefined }}
          categories={[]}
          defaultPublish
        />,
      ),
    )

    fireEvent.change(screen.getByLabelText(/^Status/), { target: { value: 'done' } })
    const box = (await screen.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(box.checked).toBe(false)

    fireEvent.change(screen.getByLabelText('Official response (optional)'), { target: { value: 'Now shipped.' } })
    await waitFor(() =>
      expect((screen.getByRole('checkbox', { name: /Publish to changelog/ }) as HTMLInputElement).checked).toBe(true),
    )
  })

  it('publishes through a custom Done status', async () => {
    let putBody: Record<string, unknown> | undefined
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === '/api/posts/1/status' && init?.method === 'PUT') {
          putBody = JSON.parse(String(init.body)) as Record<string, unknown>
          return new Response(
            JSON.stringify({ ...post, status: 'shipped', changed: true, notified: 0, failed: 0, changelogPublished: true }),
            { status: 200 },
          )
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )
    const statuses = [
      { slug: 'planned', name: '', kind: 'planned' as const, position: 0, postCount: 0 },
      { slug: 'shipped', name: 'Shipped', kind: 'done' as const, position: 0, postCount: 0 },
    ]
    render(
      view(
        <AdminActions
          post={{ ...post, status: 'planned', statusName: '', statusKind: 'planned', response: '', changelogPublishedAt: undefined }}
          categories={[]}
          statuses={statuses}
          defaultPublish
        />,
      ),
    )

    fireEvent.change(screen.getByLabelText(/^Status/), { target: { value: 'shipped' } })
    const box = (await screen.findByRole('checkbox', { name: /Publish to changelog/ })) as HTMLInputElement
    expect(box.checked).toBe(false)
    expect(box.disabled).toBe(true)

    fireEvent.change(screen.getByLabelText('Official response (optional)'), { target: { value: 'Live now.' } })
    await waitFor(() => expect(box.checked).toBe(true))
    fireEvent.click(screen.getByRole('button', { name: 'Save status' }))
    await waitFor(() =>
      expect(putBody).toEqual({
        status: 'shipped',
        response: 'Live now.',
        categoryId: null,
        publishChangelog: true,
      }),
    )
  })

  it('does not submit the status form from the merge search', async () => {
    const fetchMock = vi.fn(async (url: string) => {
      if (url.startsWith('/api/posts/similar')) {
        return new Response(JSON.stringify({ posts: [] }), { status: 200 })
      }
      throw new Error(`unexpected ${url}`)
    })
    vi.stubGlobal('fetch', fetchMock)

    render(view(<AdminActions post={{ ...post, changelogPublishedAt: undefined }} categories={[]} />))
    const search = screen.getByLabelText('Merge into another idea')
    fireEvent.change(search, { target: { value: 'dupe' } })
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    fireEvent.keyDown(search, { key: 'Enter', code: 'Enter' })
    expect(fetchMock).not.toHaveBeenCalledWith('/api/posts/1/status', expect.anything())
  })
})

describe('NewIdea draft-first flow', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    localStorage.clear()
  })

  it('lets signed-out visitors draft an idea and saves it before sending magic link', async () => {
    let linkPayload: Record<string, unknown> | undefined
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
          linkPayload = JSON.parse(String(init?.body)) as Record<string, unknown>
          return json({ ok: true })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    const view = render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <NewIdea />
        </Suspense>
      </QueryClientProvider>,
    )

    const scope = within(view.container)
    const titleInput = await scope.findByLabelText('Title')
    fireEvent.change(titleInput, { target: { value: 'Add receipt photo upload' } })
    fireEvent.keyDown(titleInput, { key: 'Enter' })
    expect(linkPayload).toBeUndefined()
    fireEvent.change(scope.getByLabelText('Email address'), { target: { value: 'user@example.com' } })
    fireEvent.click(scope.getByRole('button', { name: 'Email link & continue' }))

    await waitFor(() => expect(linkPayload?.redirect).toBe('/new?resume=1'))
    expect(JSON.parse(localStorage.getItem('wada_new_draft') ?? '{}').title).toBe('Add receipt photo upload')
  })

  it('restores the draft just verified instead of an older account draft', async () => {
    localStorage.setItem('wada_new_draft', JSON.stringify({ title: 'Guest idea', body: 'Body', categoryId: '' }))
    localStorage.setItem('wada_new_draft:7', JSON.stringify({ title: 'Older idea', body: '', categoryId: '' }))
    window.history.pushState({}, '', '/new?resume=1')
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: { id: 7, email: 'user@example.com', name: 'User', isAdmin: false, notify: true, lang: 'en' },
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [] },
          })
        }
        throw new Error(`unexpected ${url}`)
      }),
    )

    const view = render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <StrictMode>
          <Suspense fallback={<p>loading</p>}>
            <NewIdea />
          </Suspense>
        </StrictMode>
      </QueryClientProvider>,
    )

    const titleInput = await within(view.container).findByLabelText('Title')
    expect((titleInput as HTMLInputElement).value).toBe('Guest idea')
    expect(JSON.parse(localStorage.getItem('wada_new_draft:7') ?? '{}').title).toBe('Guest idea')
    expect(localStorage.getItem('wada_new_draft')).toBeNull()
  })
})

describe('PostDetail merged banner', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('shows merged target link and locks voting when mergedInto is set', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: { id: 2, email: 'lan@example.com', name: 'Lan', isAdmin: false, notify: true },
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [] },
          })
        }
        if (url === '/api/posts/1') {
          return json({
            id: 1,
            slug: 'old-idea',
            title: 'Old idea',
            status: 'open',
            mergedInto: { id: 2, slug: 'better-idea', title: 'Better idea' },
            votes: 1,
            comments: 0,
            voted: true,
            author: { id: 2, name: 'Lan' },
            createdAt: '2026-01-01T00:00:00Z',
          })
        }
        if (url === '/api/posts/1/comments') {
          return json({ comments: [] })
        }
        throw new Error(`unexpected GET ${url}`)
      }),
    )

    window.history.pushState({}, '', '/p/1-old-idea')
    const { Route } = await import('wouter')
    const view = render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <Route path="/p/:postId" component={PostDetail} />
        </Suspense>
      </QueryClientProvider>,
    )

    const scope = within(view.container)
    const link = await scope.findByRole('link', { name: 'Better idea' })
    expect(link.getAttribute('href')).toBe('/p/2-better-idea')
    const voteBtn = scope.getByRole('button', { name: /voting closed/ })
    expect((voteBtn as HTMLButtonElement).disabled).toBe(true)
  })
})

describe('SignInModal inline flow', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('sends magic link, verifies 6-digit code in place, and invokes onSignedIn', async () => {
    let signedIn = false
    const calls: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') return json({ user: signedIn ? { id: 7, email: 'lan@example.com', name: 'Lan' } : null, siteName: 'Acme' })
        if (url === '/api/auth/magic-link' && init?.method === 'POST') { calls.push('magic-link'); return json({ ok: true }) }
        if (url === '/api/auth/verify-code' && init?.method === 'POST') {
          calls.push('verify-code')
          signedIn = true
          return json({ redirect: '/' })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    const onSignedIn = vi.fn()
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <SignInModalHost />
      </QueryClientProvider>,
    )

    expect(openSignInModal({ intent: 'vote', redirect: '/', onSignedIn })).toBe(true)
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('heading', { name: 'Sign in to vote' })).toBeTruthy()

    fireEvent.change(within(dialog).getByLabelText('Email address'), { target: { value: 'lan@example.com' } })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Continue' }))

    const codeInput = await within(dialog).findByLabelText('6-digit code')
    fireEvent.change(codeInput, { target: { value: '123456' } })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Sign in' }))

    await waitFor(() => expect(onSignedIn).toHaveBeenCalledTimes(1))
    expect(calls).toEqual(['magic-link', 'verify-code'])
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })

  it('closes on Escape and backdrop click', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        if (url === '/api/me') return new Response(JSON.stringify({ user: null, siteName: 'Acme' }), { status: 200 })
        throw new Error(`unexpected ${url}`)
      }),
    )
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <SignInModalHost />
      </QueryClientProvider>,
    )

    expect(openSignInModal({ intent: 'default' })).toBe(true)
    expect(await screen.findByRole('dialog')).toBeTruthy()
    fireEvent.keyDown(document, { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())

    expect(openSignInModal({ intent: 'default' })).toBe(true)
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(dialog.parentElement!)
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })
})

describe('Vote + SignInModal + PendingVote integration', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    localStorage.clear()
  })

  const post = {
    id: 1,
    slug: 'dark-mode',
    title: 'Dark mode',
    status: 'open' as const,
    votes: 3,
    voted: false,
    author: { id: 2, name: 'Lan' },
    createdAt: '2026-01-01T00:00:00Z',
  }

  it('casts the pending vote exactly once after inline code sign-in and skips if already voted', async () => {
    let signedIn = false
    let serverVoted = false
    let voteCalls = 0
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') return json({ user: signedIn ? { id: 7, email: 'lan@example.com', name: 'Lan' } : null, siteName: 'Acme' })
        if (url === '/api/auth/magic-link' && init?.method === 'POST') return json({ ok: true })
        if (url === '/api/auth/verify-code' && init?.method === 'POST') { signedIn = true; return json({ redirect: '/' }) }
        if (url === '/api/posts/1' && (!init?.method || init.method === 'GET')) return json({ ...post, voted: serverVoted })
        if (url === '/api/posts/1/vote' && init?.method === 'POST') {
          voteCalls++
          serverVoted = !serverVoted
          return json({ voted: serverVoted, votes: serverVoted ? 4 : 3 })
        }
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const view = render(
      <QueryClientProvider client={qc}>
        <VoteButton post={post} />
        <SignInModalHost />
        <PendingVote />
      </QueryClientProvider>,
    )

    const voteBtn = screen.getByRole('button', { name: 'Vote for Dark mode (3)' }) as HTMLButtonElement
    await waitFor(() => expect(voteBtn.disabled).toBe(false))
    fireEvent.click(voteBtn)
    const dialog = await screen.findByRole('dialog')
    fireEvent.change(within(dialog).getByLabelText('Email address'), { target: { value: 'lan@example.com' } })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Continue' }))
    fireEvent.change(await within(dialog).findByLabelText('6-digit code'), { target: { value: '123456' } })
    fireEvent.click(within(dialog).getByRole('button', { name: 'Sign in' }))

    await waitFor(() => expect(voteCalls).toBe(1))
    expect(serverVoted).toBe(true)
    view.unmount()

    // Returning voter who already voted on the server must NOT be toggled off.
    signedIn = false
    serverVoted = true
    voteCalls = 0
    const qc2 = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc2}>
        <VoteButton post={post} />
        <SignInModalHost />
        <PendingVote />
      </QueryClientProvider>,
    )
    const voteBtn2 = screen.getByRole('button', { name: 'Vote for Dark mode (3)' }) as HTMLButtonElement
    await waitFor(() => expect(voteBtn2.disabled).toBe(false))
    fireEvent.click(voteBtn2)
    const dialog2 = await screen.findByRole('dialog')
    fireEvent.change(within(dialog2).getByLabelText('Email address'), { target: { value: 'lan@example.com' } })
    fireEvent.click(within(dialog2).getByRole('button', { name: 'Continue' }))
    fireEvent.change(await within(dialog2).findByLabelText('6-digit code'), { target: { value: '123456' } })
    fireEvent.click(within(dialog2).getByRole('button', { name: 'Sign in' }))

    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    await new Promise((r) => setTimeout(r, 30))
    expect(voteCalls).toBe(0)
  })
})

describe('Legacy draft links and AdminPage hash routing', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    localStorage.clear()
    window.history.pushState({}, '', '/')
  })

  it('requires review for legacy links and keeps the same submission ID when retrying after reload', async () => {
    const requests: { title: string; submissionId: string }[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string, init?: RequestInit) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') {
          return json({
            user: { id: 7, email: 'user@example.com', name: 'User', isAdmin: false, notify: true, lang: 'en' },
            siteName: 'Acme',
            site: { siteName: 'Acme', privateBoard: false, categories: [] },
          })
        }
        if (url === '/api/posts' && init?.method === 'POST') {
          const body = JSON.parse(String(init.body)) as (typeof requests)[number]
          requests.push(body)
          if (requests.length === 1) throw new Error('lost response')
          return json({ id: 10, slug: 'fresh-guest', title: body.title, status: 'open', votes: 1, comments: 0, voted: true, author: { id: 7, name: 'User' }, createdAt: '2026-01-01T00:00:00Z' })
        }
        if (url.startsWith('/api/posts/similar')) return json({ posts: [] })
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )

    window.history.pushState({}, '', '/new?resume=1&autosubmit=1')
    localStorage.setItem('wada_new_draft:7', JSON.stringify({ title: 'Old stale draft', body: '', categoryId: '' }))
    localStorage.setItem('wada_new_draft', JSON.stringify({ title: 'Fresh guest idea', body: '', categoryId: '' }))
    const showComposer = () => render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <NewIdea />
        </Suspense>
      </QueryClientProvider>,
    )
    const first = showComposer()
    expect((await screen.findByLabelText<HTMLInputElement>('Title')).value).toBe('Fresh guest idea')
    expect(requests).toHaveLength(0)
    fireEvent.click(screen.getByRole('button', { name: 'Post idea' }))
    await screen.findByRole('button', { name: 'Retry post' })
    expect(requests[0]?.submissionId).toMatch(/^[a-f0-9]{32}$/)
    first.unmount()
    showComposer()
    fireEvent.click(await screen.findByRole('button', { name: 'Retry post' }))
    await waitFor(() => expect(requests).toHaveLength(2))
    expect(requests[1]).toEqual(requests[0])
  })

  it('opens the Integrations & Data tab when loaded with #integrations', async () => {
    window.history.pushState({}, '', '/admin/settings#integrations')
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') return json({ user: { id: 1, email: 'boss@acme.com', name: 'Boss', isAdmin: true }, siteName: 'Acme', site: { siteName: 'Acme', categories: [] } })
        if (url === '/api/admin/settings') return json({ siteName: 'Acme', heroTitle: '', heroLead: '', webhookUrl: '', webhookSecretSet: false, notifyAdminsNewPost: true, privateBoard: false, allowedDomains: '', embedOrigins: '' })
        if (url === '/api/admin/users') return json({ users: [] })
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <AdminPage />
        </Suspense>
      </QueryClientProvider>,
    )

    const integrationsTab = await screen.findByRole('tab', { name: 'Integrations & Data' })
    expect(integrationsTab.getAttribute('aria-selected')).toBe('true')
  })
})

describe('Board to idea form', () => {
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
    localStorage.clear()
    window.history.replaceState({}, '', '/')
  })

  it('provides a board vote and suggests existing ideas in the share form', async () => {
    window.history.replaceState({}, '', '/')
    const existing = {
      id: 5,
      slug: 'dark-mode',
      title: 'Dark mode',
      status: 'open',
      votes: 12,
      comments: 1,
      voted: false,
      author: { id: 2, name: 'Lan' },
      createdAt: '2026-01-01T00:00:00Z',
    }
    vi.stubGlobal(
      'fetch',
      vi.fn(async (url: string) => {
        const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
        if (url === '/api/me') return json({ user: null, siteName: 'Acme', site: { siteName: 'Acme', privateBoard: false, categories: [] } })
        if (url.startsWith('/api/posts/similar')) return json({ posts: [existing] })
        if (url.startsWith('/api/posts')) return json({ posts: [existing] })
        throw new Error(`unexpected ${url}`)
      }),
    )

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <App />
      </QueryClientProvider>,
    )

    expect(await screen.findByRole('button', { name: 'Vote for Dark mode (12)' })).toBeTruthy()
    fireEvent.click(screen.getByRole('link', { name: 'Share an idea' }))
    const input = await screen.findByRole('textbox', { name: 'Title' })
    fireEvent.change(input, { target: { value: 'Dark mode theme' } })

    const similar = await screen.findByRole('complementary', { name: 'Similar ideas already posted' })
    expect(within(similar).getByRole('link', { name: 'Dark mode' })).toBeTruthy()
  })

  it('keeps the search when a request fails and lets the customer retry', async () => {
    window.history.replaceState({}, '', '/?q=csv')
    let requests = 0
    vi.stubGlobal('fetch', vi.fn(async (url: string) => {
      if (url === '/api/me') return Response.json({ user: null, siteName: 'Acme' })
      if (url === '/api/posts?q=csv') {
        requests++
        if (requests === 1) return Response.json({ error: { message: 'Unavailable' } }, { status: 503 })
        return Response.json({ posts: [] })
      }
      throw new Error(`unexpected ${url}`)
    }))

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <App />
      </QueryClientProvider>,
    )

    const search = await screen.findByRole<HTMLInputElement>('searchbox', { name: 'Search ideas' })
    expect(search.value).toBe('csv')
    fireEvent.click(await screen.findByRole('button', { name: 'Try again' }))
    expect(await screen.findByRole('heading', { name: 'No matching ideas.' })).toBeTruthy()
    expect(search.value).toBe('csv')
    expect(requests).toBe(2)
  })
})
