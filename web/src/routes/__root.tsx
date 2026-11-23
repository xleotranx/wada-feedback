import type { QueryClient } from '@tanstack/react-query'
import { createRootRouteWithContext, Link, Outlet, useRouter, type ErrorComponentProps } from '@tanstack/react-router'
import { ApiError } from '../api/client'
import { meQuery } from '../api/queries'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { Header } from '../components/Header'
import { ToastHost } from '../components/Toast'

export interface RouterContext {
  queryClient: QueryClient
}

export const Route = createRootRouteWithContext<RouterContext>()({
  loader: ({ context }) => context.queryClient.ensureQueryData(meQuery),
  component: Root,
  notFoundComponent: NotFound,
  errorComponent: RouteError,
})

function Root() {
  return (
    <>
      <a href="#main" className="skip-link">
        Skip to content
      </a>
      <Header />
      <main id="main" className="container">
        <Outlet />
      </main>
      <ToastHost />
    </>
  )
}

function NotFound() {
  return (
    <EmptyState
      title="We couldn't find that page."
      body="It may have moved or been deleted."
      action={
        <Link to="/" className={buttonClass('secondary')}>
          Back to all ideas
        </Link>
      }
    />
  )
}

function RouteError({ error, reset }: ErrorComponentProps) {
  const router = useRouter()
  const notFound = error instanceof ApiError && error.status === 404
  const msg = error instanceof Error ? error.message : 'Unexpected error'
  return (
    <EmptyState
      title={notFound ? "We couldn't find that idea." : 'Something went wrong.'}
      body={msg}
      action={
        notFound ? (
          <Link to="/" className={buttonClass('secondary')}>
            Back to all ideas
          </Link>
        ) : (
          <Button
            variant="secondary"
            onClick={() => {
              reset()
              router.invalidate()
            }}
          >
            Try again
          </Button>
        )
      }
    />
  )
}
