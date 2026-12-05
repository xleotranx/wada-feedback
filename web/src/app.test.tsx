import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { Suspense, type ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { toggleVoted } from './api/queries'
import { ImageGallery } from './components/ImageGallery'
import { ToastHost } from './components/Toast'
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
import { signInTitle } from './routes/signin'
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
  it('keeps only valid sort, status and non-empty query', () => {
    expect(validateBoardSearch({})).toEqual({})
    expect(validateBoardSearch({ sort: 'new', status: 'planned', category: 'bug', q: '  csv ' })).toEqual({
      sort: 'new',
      status: 'planned',
      category: 'bug',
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

describe('columnLink', () => {
  it('sends each column to its full list on the board', () => {
    expect(columnLink('planned')).toBe('/?status=planned')
    expect(columnLink('in_progress')).toBe('/?status=in_progress')
    // Shipped ideas read newest-first on the board too.
    expect(columnLink('done')).toBe('/?status=done&sort=new')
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
    setLang('vi')
    expect(getLang()).toBe('vi')
    expect(t('comments.other', { n: 3 })).toBe('3 bình luận')
    expect(errorText('post_closed')).toBe('Ý tưởng này đã đóng nên không thể bình chọn hay bình luận.')
    expect(errorText('some_new_code', 'Server said no.')).toBe('Server said no.')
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
    expect(screen.getByRole('link', { name: 'All ideas' })).toBeTruthy()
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
    expect(screen.getByText('Minh')).toBeTruthy()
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
          return new Response(JSON.stringify({ unread: 0, notifications }), { status: 200 })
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

    expect(await screen.findByText('Showing the latest 50 notifications.')).toBeTruthy()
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
    expect(link.getAttribute('href')).toBe('/?status=done&sort=new')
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
  const post = (id: number, title: string) => ({
    id,
    slug: `idea-${id}`,
    title,
    status: id === 2 ? 'planned' : 'open',
    votes: id,
    comments: 0,
    voted: true,
    author: { id: 9, name: 'Lan' },
    createdAt: '2026-01-01T00:00:00Z',
  })

  let patched: unknown

  function stubSettings(activity: { submitted: unknown[]; voted: unknown[] }) {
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
        if (url === '/api/me/activity') return json(activity)
        throw new Error(`unexpected ${init?.method ?? 'GET'} ${url}`)
      }),
    )
  }

  afterEach(() => {
    vi.unstubAllGlobals()
    setThemePreference('system')
    setLang('en')
  })

  it('switches appearance between System, Light, and Dark and shows user activity tabs', async () => {
    const submittedPost = post(1, 'Keyboard shortcuts')
    const votedPost = post(2, 'Slack webhooks')
    stubSettings({ submitted: [submittedPost], voted: [votedPost, submittedPost] })

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <Settings />
        </Suspense>
      </QueryClientProvider>,
    )

    // Profile + Admin badge + Submitted idea render.
    expect(await screen.findByText('Admin')).toBeTruthy()
    expect(await screen.findByText('Keyboard shortcuts')).toBeTruthy()

    // Switch to Voted tab.
    fireEvent.click(screen.getByRole('tab', { name: /Voted/ }))
    expect(await screen.findByText('Slack webhooks')).toBeTruthy()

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
    expect(screen.getByRole('tab', { name: /Đã bình chọn/ })).toBeTruthy()
    await waitFor(() => expect(patched).toEqual({ lang: 'vi' }))

    // Under the cap, no truncation hint.
    expect(screen.queryByText(/Showing the latest/)).toBeNull()
  })

  it('hints when an activity list hits the 50-item cap', async () => {
    const many = Array.from({ length: 50 }, (_, i) => post(i + 1, `Idea ${i + 1}`))
    stubSettings({ submitted: many, voted: [] })

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <Suspense fallback={<p>loading</p>}>
          <Settings />
        </Suspense>
      </QueryClientProvider>,
    )

    expect(await screen.findByText('Showing the latest 50 only.')).toBeTruthy()
  })
})

describe('ImageGallery', () => {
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
})

describe('AdminPage', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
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
            return json({ ...savedSettings, webhookSecretSet: false })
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
          })
        }
        if (url === '/api/admin/users') {
          return json({
            users: [{ id: 1, email: 'boss@acme.com', name: 'Boss', isAdmin: true, createdAt: '2026-01-01T00:00:00Z' }],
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
    fireEvent.change(headingInput, { target: { value: 'Clinic Feedback' } })
    fireEvent.click(scope.getByRole('button', { name: 'Save changes' }))
    await waitFor(() => expect((savedSettings as { heroTitle?: string })?.heroTitle).toBe('Clinic Feedback'))
    expect(scope.getByText(/widget\.js/)).toBeTruthy()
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
    fireEvent.change(scope.getByLabelText('Email address'), { target: { value: 'user@example.com' } })
    fireEvent.click(scope.getByRole('button', { name: 'Email link & continue' }))

    await waitFor(() => expect(linkPayload?.redirect).toBe('/new?resume=1'))
    expect(JSON.parse(localStorage.getItem('wada_new_draft') ?? '{}').title).toBe('Add receipt photo upload')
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
