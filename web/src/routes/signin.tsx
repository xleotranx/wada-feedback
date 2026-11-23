import { createFileRoute, Link } from '@tanstack/react-router'
import { useState, type FormEvent } from 'react'
import { useRequestLink } from '../api/queries'
import { Button } from '../components/Button'
import { Input } from '../components/Field'

export const Route = createFileRoute('/signin')({
  validateSearch: (raw: Record<string, unknown>): { redirect?: string; error?: string } => ({
    redirect: typeof raw.redirect === 'string' ? raw.redirect : undefined,
    error: typeof raw.error === 'string' ? raw.error : undefined,
  }),
  component: SignIn,
})

function SignIn() {
  const { redirect, error } = Route.useSearch()
  const navigate = Route.useNavigate()
  const [email, setEmail] = useState('')
  const requestLink = useRequestLink()

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    requestLink.mutate(
      { email, redirect },
      {
        onSuccess: () => navigate({ to: '/signin/check', search: { email } }),
      },
    )
  }

  return (
    <div className="narrow">
      <Link to="/" className="back">
        ← All ideas
      </Link>

      <header className="page-head">
        <h1>Sign in</h1>
        <p className="lead">No password needed — we&apos;ll email you a sign-in link.</p>
        {error === 'invalid_link' && (
          <p className="error-text error-note" role="alert">
            That sign-in link has already been used or expired. Request a fresh one below.
          </p>
        )}
      </header>

      <form className="stack" onSubmit={onSubmit}>
        <Input
          label="Email address"
          type="email"
          autoComplete="email"
          placeholder="you@example.com"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          error={requestLink.error?.message}
          required
          autoFocus
        />
        <Button type="submit" loading={requestLink.isPending} disabled={!email.trim()}>
          Email me a sign-in link
        </Button>
      </form>
    </div>
  )
}
