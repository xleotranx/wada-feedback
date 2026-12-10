import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link } from 'wouter'
import { useVerifyCode, useRequestLink, verifyAuthToken } from '../api/queries'
import { Button, buttonClass } from '../components/Button'
import { ArrowLeftIcon, MailIcon } from '../components/Icons'
import { toast } from '../components/Toast'
import { getLang, useT } from '../i18n'
import { buildUrl, parseFragment, safeRedirect, useDocumentTitle, useSearchParams } from '../router'
import s from './auth.module.css'

export function CheckInbox() {
  const t = useT()
  const { email, redirect, intent } = useSearchParams()
  const [link] = useState(() => parseFragment(window.location.hash))
  const recoveryRedirect = safeRedirect(link.redirect ?? redirect)
  const recoveryIntent = recoveryRedirect === '/new?resume=1' ? 'idea' : intent
  const token = link.token
  const [state, setState] = useState<'idle' | 'verifying' | 'error'>(token ? 'verifying' : 'idle')
  const started = useRef(false)
  useDocumentTitle(t('check.pageTitle'))

  useEffect(() => {
    if (!token || started.current) return
    started.current = true
    window.history.replaceState(null, '', window.location.pathname + window.location.search)
    verifyAuthToken({ token, redirect: link.redirect || '/' })
      .then((res) => window.location.replace(res.redirect)).catch(() => setState('error'))
  }, [token, link])

  if (state !== 'idle') {
    return (
      <div className={s.shell}>
        <div className={s.card}>
          <header className={s.head}>
            <h1 className={s.title}>{t('check.pageTitle')}</h1>
            {state === 'verifying' ? <p className="lead" role="status">{t('check.verifying')}</p>
              : <p className="error-text error-note" role="alert">{t('signin.expired')}</p>}
          </header>
          {state === 'error' && (
            <>
              <p className={s.note}>{t('check.sameBrowser')}</p>
              <div className={s.actions}><Link href={buildUrl('/signin', { email, redirect: recoveryRedirect, intent: recoveryIntent })} className={buttonClass('primary', true)}>{t('signin.submit')}</Link></div>
            </>
          )}
        </div>
      </div>
    )
  }

  return (
    <div className={s.shell}>
      <Link href="/" className="back"><ArrowLeftIcon size={15} /><span>{t('common.allIdeas')}</span></Link>
      <div className={s.card}>
        <div className={s.emblem} aria-hidden="true"><MailIcon size={19} /></div>
        <header className={s.head}>
          <h1 className={s.title}>{t('check.pageTitle')}</h1>
          <p className="lead">{t('check.leadPrefix')} <strong>{email || t('check.yourEmail')}</strong>{t('check.leadSuffix')}</p>
        </header>
        {intent === 'idea' && <p className={s.note}>{t('check.draftCode')}</p>}
        {email && <CodeForm email={email} redirect={redirect} />}
        <p className={s.note}>{t('check.note')}</p>
        <div className={s.actions}>
          <Link href={buildUrl('/signin', { email, redirect, intent })} className={buttonClass('secondary', true)}>{t('check.otherEmail')}</Link>
        </div>
      </div>
    </div>
  )
}

function CodeForm({ email, redirect }: { email: string; redirect?: string }) {
  const t = useT()
  const [code, setCode] = useState('')
  const verify = useVerifyCode(), requestLink = useRequestLink(), inputRef = useRef<HTMLInputElement>(null)
  const [cooldown, setCooldown] = useState(60)
  const digits = code.replace(/\D/g, '')
  useEffect(() => { const id = requestAnimationFrame(() => inputRef.current?.focus()); return () => cancelAnimationFrame(id) }, [])
  useEffect(() => {
    if (cooldown <= 0) return
    const id = window.setTimeout(() => setCooldown((n) => n - 1), 1000)
    return () => window.clearTimeout(id)
  }, [cooldown])
  const resend = () => {
    if (cooldown > 0 || requestLink.isPending) return
    requestLink.mutate({ email, redirect, lang: getLang() }, {
      onSuccess: () => { setCooldown(60); toast.info(t('check.resent')) },
      onError: (err) => toast.error(err.message),
    })
  }
  const onSubmit = (e: FormEvent) => {
    e.preventDefault(); if (digits.length !== 6 || verify.isPending) return
    verify.mutate({ email, code: digits, redirect: redirect || '/' }, { onSuccess: (res) => window.location.replace(res.redirect) })
  }
  return (
    <form className={s.codeForm} onSubmit={onSubmit} noValidate>
      <label htmlFor="signin-code" className={s.codeLabel}>{t('check.codeLabel')}</label>
      <div className={s.codeRow}>
        <input ref={inputRef} id="signin-code" className={s.codeInput} inputMode="numeric" autoComplete="one-time-code"
          placeholder="123456" value={code} onChange={(e) => { setCode(e.target.value.replace(/[^\d ]/g, '')); if (verify.isError) verify.reset() }}
          aria-invalid={verify.isError || undefined} aria-describedby={verify.isError ? 'signin-code-error' : undefined} />
        <Button type="submit" loading={verify.isPending} disabled={digits.length !== 6}>{t('check.codeSubmit')}</Button>
      </div>
      {verify.isError && <p id="signin-code-error" className="error-text small" role="alert">{verify.error.message}</p>}
      <div className={s.actions}>
        <Button type="button" variant="secondary" block loading={requestLink.isPending} disabled={cooldown > 0} onClick={resend}>
          {cooldown > 0 ? t('check.resendIn', { n: cooldown }) : t('check.resend')}
        </Button>
        {requestLink.error && <p className="error-text small error-note" role="alert">{requestLink.error.message}</p>}
      </div>
    </form>
  )
}
