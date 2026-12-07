import { QueryErrorResetBoundary, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { Component, Suspense, useEffect, useRef, type ReactNode } from 'react'
import { Link, Redirect, Route, Switch, useLocation } from 'wouter'
import { ApiError } from './api/client'
import { meQuery } from './api/queries'
import { applyBrand } from './brand'
import { saveEmbedToken } from './embedAuth'
import { Button, buttonClass } from './components/Button'
import { EmptyState } from './components/EmptyState'
import { Header } from './components/Header'
import { PendingVote } from './components/PendingVote'
import { ToastHost } from './components/Toast'
import { t, useT } from './i18n'
import { buildUrl, rememberReturnPath, useDocumentTitle } from './router'
import { Board } from './routes/index'
import { AdminPage } from './routes/admin'
import { InsightsPage } from './routes/insights'
import { ChangelogPage } from './routes/changelog'
import { EmbedPage } from './routes/embed'
import { EmbedAuth } from './routes/embed-auth'
import { NewIdea } from './routes/new'
import { NotificationsPage } from './routes/notifications'
import { PostDetail } from './routes/p.$postId'
import { RoadmapPage } from './routes/roadmap'
import { TriagePage } from './routes/triage'
import { Settings } from './routes/settings'
import { SignIn } from './routes/signin'
import { CheckInbox } from './routes/signin_.check'
import { Unsubscribed } from './routes/unsubscribed'
import { Welcome } from './routes/welcome'

// Scroll position per path, so Back returns to the row you left.
const scrollY = new Map<string, number>()
let lastScroll = 0
// Tracked live: by the time a route effect runs, the new page has already replaced the DOM.
window.addEventListener('scroll', () => (lastScroll = window.scrollY), { passive: true })

export function App() {
  const t = useT()
  const [location] = useLocation()
  const qc = useQueryClient()
  const mainRef = useRef<HTMLElement>(null)
  const prevLocation = useRef(location)

  // Warm /api/me once so Header and protected routes resolve immediately.
  useEffect(() => {
    void qc.prefetchQuery(meQuery)
  }, [qc])

  // A new page: restore its scroll position and hand focus to the content.
  useEffect(() => {
    rememberReturnPath(location)
    const from = prevLocation.current
    if (from === location) return
    prevLocation.current = location
    scrollY.set(from, lastScroll)
    mainRef.current?.focus()
    // shortcut: runs before the new page lays out, so an uncached route clamps to the top
    requestAnimationFrame(() => window.scrollTo(0, scrollY.get(location) ?? 0))
  }, [location])

  // The sign-in popup posts the bearer token here; it must be handled on every
  // route, not only /embed, because the iframe can navigate inside the board.
  useEffect(() => {
    if (window.self === window.top) return
    function onMessage(e: MessageEvent) {
      if (e.origin !== window.location.origin) return
      const data = e.data as { type?: string; token?: unknown; expiresAt?: unknown } | null
      if (!data || data.type !== 'wada-feedback:auth' || typeof data.token !== 'string') return
      saveEmbedToken(data.token, typeof data.expiresAt === 'number' ? data.expiresAt : undefined)
      qc.clear() // refetch /me and every page with the new identity
    }
    window.addEventListener('message', onMessage)
    return () => window.removeEventListener('message', onMessage)
  }, [qc])

  // Inside the widget iframe the site header/menu would duplicate the host page.
  const isEmbed = location === '/embed' || location === '/embed-auth' || window.self !== window.top

  return (
    <>
      <a href="#main" className="skip-link">
        {t('common.skipToContent')}
      </a>
      {!isEmbed && <Header />}
      <main id="main" className="container" ref={mainRef} tabIndex={-1}>
        <QueryErrorResetBoundary>
          {({ reset }) => (
            <ErrorBoundary resetKey={location} onReset={reset}>
              <Suspense fallback={<PageSkeleton />}>
                <Switch>
                  <Route path="/">{() => <PrivateGate><Board /></PrivateGate>}</Route>
                  <Route path="/new">{() => <PrivateGate><NewIdea /></PrivateGate>}</Route>
                  <Route path="/p/:postId">{() => <PrivateGate><PostDetail /></PrivateGate>}</Route>
                  <Route path="/roadmap">{() => <PrivateGate><RoadmapPage /></PrivateGate>}</Route>
                  <Route path="/changelog">{() => <PrivateGate><ChangelogPage /></PrivateGate>}</Route>
                  <Route path="/notifications">{() => <PrivateGate><NotificationsPage /></PrivateGate>}</Route>
                  <Route path="/admin" component={TriagePage} />
                  <Route path="/admin/insights" component={InsightsPage} />
                  <Route path="/admin/settings" component={AdminPage} />
                  <Route path="/embed" component={EmbedPage} />
                  <Route path="/embed-auth" component={EmbedAuth} />
                  <Route path="/signin" component={SignIn} />
                  <Route path="/signin/check" component={CheckInbox} />
                  <Route path="/welcome" component={Welcome} />
                  <Route path="/settings" component={Settings} />
                  <Route path="/unsubscribed" component={Unsubscribed} />
                  <Route component={NotFound} />
                </Switch>
              </Suspense>
            </ErrorBoundary>
          )}
        </QueryErrorResetBoundary>
      </main>
      <ToastHost />
      {!isEmbed && <PendingVote />}
      <BrandStyle />
    </>
  )
}

/** Applies the workspace accent colour from settings to the theme tokens. */
function BrandStyle() {
  const { data: me } = useQuery(meQuery)
  const accent = me?.site?.accentColor
  useEffect(() => applyBrand(accent), [accent])
  return null
}

function PrivateGate({ children }: { children: ReactNode }) {
  const { data: me } = useSuspenseQuery(meQuery)
  if (me.site?.privateBoard && !me.user) {
    const here = `${window.location.pathname}${window.location.search}`
    return <Redirect to={buildUrl('/signin', { redirect: here })} replace />
  }
  return <>{children}</>
}

function PageSkeleton() {
  const t = useT()
  return (
    <div className="page-skeleton" role="status" aria-busy="true" aria-label={t('common.loading')}>
      <div className="skel-bar" style={{ width: '42%', height: 28 }} />
      <div className="skel-bar" style={{ width: '64%', height: 18 }} />
      <div className="skel-bar" style={{ width: '100%', height: 76, marginTop: 16 }} />
      <div className="skel-bar" style={{ width: '100%', height: 76 }} />
      <div className="skel-bar" style={{ width: '100%', height: 76 }} />
    </div>
  )
}

function NotFound() {
  const t = useT()
  useDocumentTitle(t('notFound.pageTitle'))
  return (
    <EmptyState
      title={t('notFound.title')}
      body={t('notFound.body')}
      action={
        <Link href="/" className={buttonClass('secondary')}>
          {t('notFound.back')}
        </Link>
      }
    />
  )
}

interface ErrorBoundaryProps {
  resetKey: string
  onReset: () => void
  children: ReactNode
}

interface ErrorBoundaryState {
  error: unknown
}

class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  state: ErrorBoundaryState = { error: null }

  static getDerivedStateFromError(error: unknown): ErrorBoundaryState {
    return { error }
  }

  // The failed route never rendered, so its title was never set; name the failure here.
  componentDidCatch(error: unknown) {
    document.title =
      error instanceof ApiError && error.status === 404
        ? t('errorBoundary.pageTitleNotFound')
        : t('errorBoundary.pageTitleError')
  }

  componentDidUpdate(prev: ErrorBoundaryProps) {
    if (this.state.error && prev.resetKey !== this.props.resetKey) {
      this.setState({ error: null })
    }
  }

  render() {
    const { error } = this.state
    if (!error) return this.props.children

    const notFound = error instanceof ApiError && error.status === 404
    const unauthorized = error instanceof ApiError && error.status === 401
    // Server messages are user-facing; anything else (usually "Failed to fetch") is not.
    const msg = error instanceof ApiError ? error.message : t('errorBoundary.body')
    const title = unauthorized
      ? t('error.unauthorized')
      : notFound
        ? t('error.post_not_found')
        : t('errorBoundary.title')
    const body = unauthorized
      ? t('errorBoundary.sessionExpired')
      : notFound
        ? t('notFound.body')
        : msg
    // Read the URL here: App does not re-render on query-only changes.
    const signInHref = buildUrl('/signin', {
      redirect: `${window.location.pathname}${window.location.search}`,
    })
    return (
      <div role="alert">
        <EmptyState
          title={title}
          body={body}
          action={
            unauthorized ? (
              <Link href={signInHref} className={buttonClass('secondary')}>
                {t('common.signIn')}
              </Link>
            ) : notFound ? (
              <Link href="/" className={buttonClass('secondary')}>
                {t('notFound.back')}
              </Link>
            ) : (
              <Button
                variant="secondary"
                onClick={() => {
                  this.props.onReset()
                  this.setState({ error: null })
                }}
              >
                {t('errorBoundary.retry')}
              </Button>
            )
          }
        />
      </div>
    )
  }
}
