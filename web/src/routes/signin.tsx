import { useState, type FormEvent } from 'react'
import { Link, useLocation } from 'wouter'
import { useRequestLink } from '../api/queries'
import { Button } from '../components/Button'
import { Input } from '../components/Field'
import { ArrowLeftIcon, BrandMark } from '../components/Icons'
import { buildUrl, safeRedirect, useSearchParams } from '../router'
import s from './auth.module.css'

export function SignIn() {
  const params = useSearchParams()
  const redirect = safeRedirect(params.redirect)
  const error = params.error
  const [, navigate] = useLocation()
  const [email, setEmail] = useState('')
  const requestLink = useRequestLink()

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    requestLink.mutate(
      { email, redirect },
      {
        onSuccess: () => navigate(buildUrl('/signin/check', { email })),
      },
    )
  }

  return (
    <div className={s.shell}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={15} />
        <span>All ideas</span>
      </Link>

      <div className={s.card}>
        <div className={s.emblem} aria-hidden="true">
          <BrandMark size={20} />
        </div>
        <header className={s.head}>
          <h1 className={s.title}>Sign in</h1>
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
          <Button type="submit" block loading={requestLink.isPending} disabled={!email.trim()}>
            Email me a sign-in link
          </Button>
        </form>
      </div>
    </div>
  )
}
