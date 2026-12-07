import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link } from 'wouter'
import { api } from '../api/client'
import { useVerifyCode } from '../api/queries'
import { Button, buttonClass } from '../components/Button'
import { ArrowLeftIcon, MailIcon } from '../components/Icons'
import { useT } from '../i18n'
import { buildUrl, parseFragment, useDocumentTitle, useSearchParams } from '../router'
import s from './auth.module.css'

type State = 'idle' | 'verifying' | 'error'

export function CheckInbox() {
  const t = useT()
  const { email, redirect, intent } = useSearchParams()
  // The email link carries the token in the fragment, so it never reaches the
  // server or proxy logs. Capture it once; the URL is scrubbed below.
  const [link] = useState(() => parseFragment(window.location.hash))
  const token = link.token
  const [state, setState] = useState<State>(token ? 'verifying' : 'idle')
  const started = useRef(false)
  useDocumentTitle(t('check.pageTitle'))

  useEffect(() => {
    if (!token || started.current) return
    started.current = true
    window.history.replaceState(null, '', window.location.pathname + window.location.search)
    api
      .post<{ redirect: string }>('/auth/verify', {
        token,
        redirect: link.redirect || '/',
      })
      // Full reload so /api/me and every cached query start from the new session.
      .then((res) => window.location.replace(res.redirect))
      .catch(() => setState('error'))
  }, [token, link])

  if (state === 'verifying') {
    return (
      <div className={s.shell}>
        <div className={s.card}>
          <header className={s.head}>
            <h1 className={s.title}>{t('check.pageTitle')}</h1>
            <p className="lead" role="status">
              {t('check.verifying')}
            </p>
          </header>
        </div>
      </div>
    )
  }

  if (state === 'error') {
    return (
      <div className={s.shell}>
        <div className={s.card}>
          <header className={s.head}>
            <h1 className={s.title}>{t('check.pageTitle')}</h1>
            <p className="error-text error-note" role="alert">
              {t('signin.expired')}
            </p>
          </header>
          <p className={s.note}>{t('check.sameBrowser')}</p>
          <div className={s.actions}>
            <Link
              href={buildUrl('/signin', { redirect, intent })}
              className={buttonClass('primary', true)}
            >
              {t('signin.submit')}
            </Link>
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className={s.shell}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={15} />
        <span>{t('common.allIdeas')}</span>
      </Link>

      <div className={s.card}>
        <div className={s.emblem} aria-hidden="true">
          <MailIcon size={19} />
        </div>
        <header className={s.head}>
          <h1 className={s.title}>{t('check.pageTitle')}</h1>
          <p className="lead">
            {t('check.leadPrefix')} <strong>{email || t('check.yourEmail')}</strong>
            {t('check.leadSuffix')}
          </p>
        </header>
        {email && <CodeForm email={email} redirect={redirect} />}
        <p className={s.note}>{t('check.note')}</p>
        <div className={s.actions}>
          <Link
            href={buildUrl('/signin', { email, redirect, intent })}
            className={buttonClass('secondary', true)}
          >
            {t('check.otherEmail')}
          </Link>
        </div>
      </div>
    </div>
  )
}

/** The sign-in email also carries a 6-digit code, for when the link opens elsewhere. */
function CodeForm({ email, redirect }: { email: string; redirect?: string }) {
  const t = useT()
  const [code, setCode] = useState('')
  const verify = useVerifyCode()
  const digits = code.replace(/\D/g, '')

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (digits.length !== 6 || verify.isPending) return
    verify.mutate(
      { email, code: digits, redirect: redirect || '/' },
      // Full reload so /api/me and every cached query start from the new session.
      { onSuccess: (res) => window.location.replace(res.redirect) },
    )
  }

  return (
    <form className={s.codeForm} onSubmit={onSubmit} noValidate>
      <label htmlFor="signin-code" className={s.codeLabel}>
        {t('check.codeLabel')}
      </label>
      <div className={s.codeRow}>
        <input
          id="signin-code"
          className={s.codeInput}
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9]*"
          maxLength={7}
          placeholder="123456"
          value={code}
          onChange={(e) => setCode(e.target.value.replace(/[^\d ]/g, ''))}
          aria-invalid={verify.isError || undefined}
          aria-describedby={verify.isError ? 'signin-code-error' : undefined}
        />
        <Button type="submit" loading={verify.isPending} disabled={digits.length !== 6}>
          {t('check.codeSubmit')}
        </Button>
      </div>
      {verify.isError && (
        <p id="signin-code-error" className="error-text small" role="alert">
          {verify.error.message}
        </p>
      )}
    </form>
  )
}
