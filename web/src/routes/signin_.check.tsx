import { useEffect, useRef, useState } from 'react'
import { Link } from 'wouter'
import { api } from '../api/client'
import { buttonClass } from '../components/Button'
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
