import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { meQuery, mintEmbedToken, useRequestLink } from '../api/queries'
import { Button } from '../components/Button'
import { Input } from '../components/Field'
import { getLang, useT } from '../i18n'
import { useDocumentTitle } from '../router'
import s from './auth.module.css'

// Top-level popup opened by the widget. The cookie works here, so it can mint
// the bearer token the cross-site iframe cannot get from a cookie.
export function EmbedAuth() {
  const t = useT()
  const [email, setEmail] = useState('')
  const [sent, setSent] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)
  const minted = useRef(false)
  const requestLink = useRequestLink()
  const { data: me } = useQuery({
    ...meQuery,
    // The emailed link opens in another tab; watch until that session appears.
    refetchInterval: (query) => (query.state.data?.user ? false : 2000),
  })
  useDocumentTitle(t('embedAuth.title'))

  useEffect(() => {
    if (!me?.user || minted.current) return
    minted.current = true
    if (!window.opener) {
      setDone(true)
      return
    }
    mintEmbedToken()
      .then((res) => {
        // The iframe that opened us is on this origin; any other opener is
        // refused by the browser because targetOrigin is our own origin.
        window.opener?.postMessage(
          { type: 'wada-feedback:auth', token: res.token, expiresAt: res.expiresAt },
          window.location.origin,
        )
        setDone(true)
        window.setTimeout(() => window.close(), 600)
      })
      .catch((e) => setError(e instanceof Error ? e.message : t('error.unknown')))
  }, [me?.user, t])

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    requestLink.mutate(
      { email, redirect: '/embed-auth', lang: getLang() },
      { onSuccess: () => setSent(true), onError: (err) => setError(err.message) },
    )
  }

  return (
    <div className={s.shell}>
      <div className={s.card}>
        <header className={s.head}>
          <h1 className={s.title}>{t('embedAuth.title')}</h1>
          <p className="lead">
            {done ? t('embedAuth.done') : me?.user ? t('embedAuth.finishing') : t('embedAuth.lead')}
          </p>
        </header>
        {error && (
          <p className="error-text" role="alert">
            {error}
          </p>
        )}
        {!done && !me?.user && (
          sent ? (
            <p className="muted small" role="status">
              {t('embedAuth.waiting')}
            </p>
          ) : (
            <form className="stack" onSubmit={onSubmit}>
              <Input
                label={t('signin.emailLabel')}
                type="email"
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
                autoFocus
              />
              <Button type="submit" block loading={requestLink.isPending} disabled={!email.trim()}>
                {t('signin.submit')}
              </Button>
            </form>
          )
        )}
        {done && !window.opener && <p className="muted small">{t('embedAuth.closeTab')}</p>}
      </div>
    </div>
  )
}
