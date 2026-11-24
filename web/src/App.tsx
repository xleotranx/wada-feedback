import { QueryErrorResetBoundary, useQueryClient } from '@tanstack/react-query'
import { Component, Suspense, useEffect, type ReactNode } from 'react'
import { Link, Route, Switch, useLocation } from 'wouter'
import { ApiError } from './api/client'
import { meQuery } from './api/queries'
import { Button, buttonClass } from './components/Button'
import { EmptyState } from './components/EmptyState'
import { Header } from './components/Header'
import { ToastHost } from './components/Toast'
import { Board } from './routes/index'
import { NewIdea } from './routes/new'
import { PostDetail } from './routes/p.$postId'
import { RoadmapPage } from './routes/roadmap'
import { SignIn } from './routes/signin'
import { CheckInbox } from './routes/signin_.check'
import { Welcome } from './routes/welcome'

export function App() {
  const [location] = useLocation()
  const qc = useQueryClient()

  // Warm /api/me once so Header and protected routes resolve immediately.
  useEffect(() => {
    void qc.prefetchQuery(meQuery)
  }, [qc])

  // Restore scroll position on route change.
  useEffect(() => {
    window.scrollTo(0, 0)
  }, [location])

  return (
    <>
      <a href="#main" className="skip-link">
        Skip to content
      </a>
      <Header />
      <main id="main" className="container">
        <QueryErrorResetBoundary>
          {({ reset }) => (
            <ErrorBoundary resetKey={location} onReset={reset}>
              <Suspense fallback={<PageSkeleton />}>
                <Switch>
                  <Route path="/" component={Board} />
                  <Route path="/new" component={NewIdea} />
                  <Route path="/p/:postId" component={PostDetail} />
                  <Route path="/roadmap" component={RoadmapPage} />
                  <Route path="/signin" component={SignIn} />
                  <Route path="/signin/check" component={CheckInbox} />
                  <Route path="/welcome" component={Welcome} />
                  <Route component={NotFound} />
                </Switch>
              </Suspense>
            </ErrorBoundary>
          )}
        </QueryErrorResetBoundary>
      </main>
      <ToastHost />
    </>
  )
}

function PageSkeleton() {
  return (
    <div className="page-skeleton" aria-busy="true" aria-label="Loading">
      <div className="skel-bar" style={{ width: '42%', height: 28 }} />
      <div className="skel-bar" style={{ width: '64%', height: 18 }} />
      <div className="skel-bar" style={{ width: '100%', height: 76, marginTop: 16 }} />
      <div className="skel-bar" style={{ width: '100%', height: 76 }} />
      <div className="skel-bar" style={{ width: '100%', height: 76 }} />
    </div>
  )
}

function NotFound() {
  return (
    <EmptyState
      title="We couldn't find that page."
      body="It may have moved or been deleted."
      action={
        <Link href="/" className={buttonClass('secondary')}>
          Back to all ideas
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

  componentDidUpdate(prev: ErrorBoundaryProps) {
    if (this.state.error && prev.resetKey !== this.props.resetKey) {
      this.setState({ error: null })
    }
  }

  render() {
    const { error } = this.state
    if (!error) return this.props.children

    const notFound = error instanceof ApiError && error.status === 404
    const msg = error instanceof Error ? error.message : 'Unexpected error'
    return (
      <EmptyState
        title={notFound ? "We couldn't find that idea." : 'Something went wrong.'}
        body={notFound ? 'It may have moved or been deleted.' : msg}
        action={
          notFound ? (
            <Link href="/" className={buttonClass('secondary')}>
              Back to all ideas
            </Link>
          ) : (
            <Button
              variant="secondary"
              onClick={() => {
                this.props.onReset()
                this.setState({ error: null })
              }}
            >
              Try again
            </Button>
          )
        }
      />
    )
  }
}
