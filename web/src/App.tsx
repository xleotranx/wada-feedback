import { QueryErrorResetBoundary, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { Component, lazy, Suspense, useEffect, useRef, type ReactNode } from 'react'
import { Link, Redirect, Route, Switch, useLocation, useSearch } from 'wouter'
import { ApiError } from './api/client'
import { meQuery } from './api/queries'
import { applyBrand } from './brand'
import { Button, buttonClass } from './components/Button'
import { EmptyState } from './components/EmptyState'
import { Header } from './components/Header'
import { MoonIcon, SunIcon } from './components/Icons'
import { LanguageSwitch } from './components/LanguageSwitch'
import { PendingVote } from './components/PendingVote'
import { SignInModalHost } from './components/SignInModal'
import { ToastHost } from './components/Toast'
import { saveEmbedToken } from './embedAuth'
import { t, useT } from './i18n'
import { buildUrl, rememberReturnPath, useDocumentTitle } from './router'
import { useTheme } from './theme'
import { ChangelogPage } from './routes/changelog'
import { EmbedPage } from './routes/embed'
import { EmbedAuth } from './routes/embed-auth'
import { Board } from './routes/index'
import { NewIdea } from './routes/new'
import { NotificationsPage } from './routes/notifications'
import { PostDetail } from './routes/p.$postId'
import { RoadmapPage } from './routes/roadmap'
import { Settings } from './routes/settings'
import { SignIn } from './routes/signin'
import { CheckInbox } from './routes/signin_.check'
import { Unsubscribed } from './routes/unsubscribed'
import { Welcome } from './routes/welcome'

const AdminPage = lazy(() => import('./routes/admin').then(({ AdminPage }) => ({ default: AdminPage })))
const InsightsPage = lazy(() => import('./routes/insights').then(({ InsightsPage }) => ({ default: InsightsPage })))
const TriagePage = lazy(() => import('./routes/triage').then(({ TriagePage }) => ({ default: TriagePage })))

const scrollY = new Map<string, number>()
let lastScroll = 0
window.addEventListener('scroll', () => (lastScroll = window.scrollY), { passive: true })

export function App() {
  const t = useT()
  const [location] = useLocation()
  const search = useSearch()
  const qc = useQueryClient()
  const mainRef = useRef<HTMLElement>(null), prevLocation = useRef(location)

  const isEmbed = location === '/embed' || location === '/embed-auth' || window.self !== window.top
  const { resolved: theme, toggle: toggleTheme } = useTheme()
  const themeLabel = theme === 'dark' ? t('header.themeLight') : t('header.themeDark')

  useEffect(() => { void qc.prefetchQuery(meQuery) }, [qc])
  useEffect(() => {
    rememberReturnPath(location, search)
    const from = prevLocation.current
    if (from === location) return
    prevLocation.current = location
    scrollY.set(from, lastScroll)
    mainRef.current?.focus()
    requestAnimationFrame(() => window.scrollTo(0, scrollY.get(location) ?? 0))
  }, [location, search])

  useEffect(() => {
    if (window.self === window.top) return
    const onMessage = (e: MessageEvent) => {
      if (e.origin !== window.location.origin) return
      const data = e.data as { type?: string; token?: unknown; expiresAt?: unknown } | null
      if (!data || data.type !== 'wada-feedback:auth' || typeof data.token !== 'string') return
      saveEmbedToken(data.token, typeof data.expiresAt === 'number' ? data.expiresAt : undefined)
      void qc.invalidateQueries()
    }
    window.addEventListener('message', onMessage)
    return () => window.removeEventListener('message', onMessage)
  }, [qc])

  return (
    <>
      <a href="#main" className="skip-link">{t('common.skipToContent')}</a>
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
      {!isEmbed && (
        <footer className="container site-footer">
          <LanguageSwitch compact />
          <Button variant="ghost" iconOnly onClick={toggleTheme} aria-label={themeLabel} title={themeLabel}>
            {theme === 'dark' ? <SunIcon size={15} /> : <MoonIcon size={15} />}
          </Button>
        </footer>
      )}
      <ToastHost />
      {!isEmbed && <SignInModalHost />}
      {!isEmbed && <PendingVote />}
      <BrandStyle />
    </>
  )
}

function BrandStyle() {
  const { data: me } = useQuery(meQuery)
  const accent = me?.site?.accentColor
  useEffect(() => applyBrand(accent), [accent])
  return null
}

function PrivateGate({ children }: { children: ReactNode }) {
  const { data: me } = useSuspenseQuery(meQuery)
  if (me.site?.privateBoard && !me.user) {
    return <Redirect to={buildUrl('/signin', { redirect: `${window.location.pathname}${window.location.search}` })} replace />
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
  return <EmptyState title={t('notFound.title')} body={t('notFound.body')}
    action={<Link href="/" className={buttonClass('secondary')}>{t('notFound.back')}</Link>} />
}

interface ErrorBoundaryProps { resetKey: string; onReset: () => void; children: ReactNode }
class ErrorBoundary extends Component<ErrorBoundaryProps, { error: unknown }> {
  state: { error: unknown } = { error: null }
  static getDerivedStateFromError(error: unknown) { return { error } }
  componentDidCatch(error: unknown) {
    document.title = error instanceof ApiError && error.status === 404 ? t('errorBoundary.pageTitleNotFound') : t('errorBoundary.pageTitleError')
  }
  componentDidUpdate(prev: ErrorBoundaryProps) {
    if (this.state.error && prev.resetKey !== this.props.resetKey) this.setState({ error: null })
  }
  render() {
    const { error } = this.state
    if (!error) return this.props.children
    const notFound = error instanceof ApiError && error.status === 404
    const unauthorized = error instanceof ApiError && error.status === 401
    const msg = error instanceof ApiError ? error.message : t('errorBoundary.body')
    const signInHref = buildUrl('/signin', { redirect: `${window.location.pathname}${window.location.search}` })
    return (
      <div role="alert">
        <EmptyState
          title={unauthorized ? t('error.unauthorized') : notFound ? t('error.post_not_found') : t('errorBoundary.title')}
          body={unauthorized ? t('errorBoundary.sessionExpired') : notFound ? t('notFound.body') : msg}
          action={
            unauthorized ? <Link href={signInHref} className={buttonClass('secondary')}>{t('common.signIn')}</Link>
              : notFound ? <Link href="/" className={buttonClass('secondary')}>{t('notFound.back')}</Link>
                : <Button variant="secondary" onClick={() => { this.props.onReset(); this.setState({ error: null }) }}>{t('errorBoundary.retry')}</Button>
          }
        />
      </div>
    )
  }
}
