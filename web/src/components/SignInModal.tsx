import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useLocation } from 'wouter'
import { meQuery, useRequestLink, useVerifyCode } from '../api/queries'
import { getLang, useT, type MessageKey } from '../i18n'
import { Button } from './Button'
import { Input } from './Field'
import { BrandMark, MailIcon, XIcon } from './Icons'
import { lockPageScroll } from './scrollLock'
import { toast } from './Toast'
import s from './SignInModal.module.css'

export type SignInIntent = 'vote' | 'idea' | 'comment' | 'default'
export interface SignInRequest {
  intent?: SignInIntent
  redirect?: string
  onSignedIn?: () => void
}

const listeners = new Set<(req: SignInRequest) => void>()
let nextModalId = 1

export function openSignInModal(req: SignInRequest = {}): boolean {
  if (listeners.size === 0) return false
  listeners.forEach((fn) => fn(req))
  return true
}

function intentTitle(intent: SignInIntent | undefined): MessageKey {
  if (intent === 'idea') return 'signin.intentIdea'
  if (intent === 'vote') return 'signin.intentVote'
  if (intent === 'comment') return 'signin.intentComment'
  return 'signin.intentDefault'
}

export function SignInModalHost() {
  const [location] = useLocation()
  const [state, setState] = useState<{ id: number; req: SignInRequest } | null>(null)
  const returnFocus = useRef<HTMLElement | null>(null)
  const prevLocation = useRef(location)

  useEffect(() => {
    const open = (next: SignInRequest) => {
      setState((prev) => {
        if (!prev) returnFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
        return { id: nextModalId++, req: next }
      })
    }
    listeners.add(open)
    return () => { listeners.delete(open) }
  }, [])

  useEffect(() => {
    if (prevLocation.current === location) return
    prevLocation.current = location
    setState(null)
  }, [location])

  const close = () => {
    setState(null)
    const target = returnFocus.current
    returnFocus.current = null
    requestAnimationFrame(() => target?.focus())
  }

  if (!state) return null
  return <SignInDialog key={state.id} req={state.req} onClose={close} />
}

function SignInDialog({ req, onClose }: { req: SignInRequest; onClose: () => void }) {
  const t = useT()
  const { data: me } = useQuery(meQuery)
  const requestLink = useRequestLink(), verifyCode = useVerifyCode()
  const [step, setStep] = useState<'email' | 'code'>('email')
  const [email, setEmail] = useState('')
  const [code, setCode] = useState('')
  const [cooldown, setCooldown] = useState(0)
  const dialogRef = useRef<HTMLDivElement>(null), codeRef = useRef<HTMLInputElement>(null)
  const isAuthRoute = window.location.pathname === '/signin' || window.location.pathname === '/signin/check'
  const fallback = isAuthRoute ? '/' : (`${window.location.pathname}${window.location.search}` || '/')
  const redirect = req.redirect || fallback
  const digits = code.replace(/\D/g, '')

  useEffect(() => {
    if (me?.user && !verifyCode.isPending && !verifyCode.isSuccess) onClose()
  }, [me?.user, verifyCode.isPending, verifyCode.isSuccess, onClose])

  useEffect(() => {
    const unlock = lockPageScroll()
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') { e.stopPropagation(); onClose(); return }
      if (e.key !== 'Tab' || !dialogRef.current) return
      const items = [...dialogRef.current.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), input:not([disabled]), [tabindex]:not([tabindex="-1"])')].filter((el) => el.offsetParent !== null)
      const first = items[0], last = items[items.length - 1]
      if (!first || !last) return
      if (!dialogRef.current.contains(document.activeElement)) { e.preventDefault(); (e.shiftKey ? last : first).focus(); return }
      if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus() }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus() }
    }
    document.addEventListener('keydown', onKeyDown)
    return () => { unlock(); document.removeEventListener('keydown', onKeyDown) }
  }, [onClose])

  useEffect(() => {
    if (step !== 'code') return
    const id = requestAnimationFrame(() => codeRef.current?.focus())
    return () => cancelAnimationFrame(id)
  }, [step])

  useEffect(() => {
    if (cooldown <= 0) return
    const id = window.setTimeout(() => setCooldown((n) => n - 1), 1000)
    return () => window.clearTimeout(id)
  }, [cooldown])

  function sendLink(e: FormEvent) {
    e.preventDefault()
    if (!email.trim() || requestLink.isPending) return
    requestLink.mutate({ email: email.trim(), redirect, lang: getLang() }, {
      onSuccess: () => { setCode(''); verifyCode.reset(); setCooldown(60); setStep('code') },
    })
  }

  function submitCode(e: FormEvent) {
    e.preventDefault()
    if (digits.length !== 6 || verifyCode.isPending) return
    verifyCode.mutate({ email: email.trim(), code: digits, redirect }, {
      onSuccess: () => { onClose(); req.onSignedIn?.() },
    })
  }

  function resend() {
    if (cooldown > 0 || requestLink.isPending) return
    requestLink.mutate({ email: email.trim(), redirect, lang: getLang() }, {
      onSuccess: () => { setCooldown(60); toast.info(t('check.resent')) },
      onError: (err) => toast.error(err.message),
    })
  }

  return (
    <div className={s.backdrop} onClick={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <div ref={dialogRef} className={s.dialog} role="dialog" aria-modal="true" aria-labelledby="signin-modal-title">
        <div className={s.head}>
          <div>
            <div className={s.emblem} aria-hidden="true">
              {step === 'email' ? <BrandMark size={20} /> : <MailIcon size={18} />}
            </div>
            <h2 id="signin-modal-title" className={s.title}>
              {step === 'email' ? t(intentTitle(req.intent)) : t('check.pageTitle')}
            </h2>
            <p className={s.lead}>
              {step === 'email'
                ? (me?.site?.privateBoard ? t('signin.privateLead') : t('signin.lead'))
                : <>{t('modal.codePrompt')} <strong>{email.trim()}</strong>.</>}
            </p>
          </div>
          <button type="button" className={s.close} onClick={onClose} aria-label={t('modal.close')}><XIcon size={16} /></button>
        </div>

        {step === 'email' ? (
          <form className="stack" onSubmit={sendLink}>
            <Input label={t('signin.emailLabel')} type="email" autoComplete="email"
              placeholder={t('signin.emailPlaceholder')} value={email}
              onChange={(e) => { setEmail(e.target.value); if (requestLink.error) requestLink.reset() }}
              error={requestLink.error?.message} required autoFocus />
            <Button type="submit" block loading={requestLink.isPending} disabled={!email.trim()}>{t('modal.emailSubmit')}</Button>
          </form>
        ) : (
          <form className="stack" onSubmit={submitCode} noValidate>
            <div className={s.codeRow}>
              <input ref={codeRef} className={s.codeInput} inputMode="numeric" autoComplete="one-time-code"
                aria-label={t('modal.codeLabel')} placeholder="123456" value={code}
                onChange={(e) => { setCode(e.target.value.replace(/[^\d ]/g, '')); if (verifyCode.isError) verifyCode.reset() }}
                aria-invalid={verifyCode.isError || undefined}
                aria-describedby={verifyCode.isError ? 'modal-code-error' : undefined} />
              <Button type="submit" loading={verifyCode.isPending} disabled={digits.length !== 6}>{t('check.codeSubmit')}</Button>
            </div>
            {verifyCode.isError && <p id="modal-code-error" className="error-text small" role="alert">{verifyCode.error.message}</p>}
            <p className={s.note}>{t('check.note')}</p>
            <div className={s.footerActions}>
              <Button type="button" variant="ghost" size="sm" onClick={() => { requestLink.reset(); setStep('email') }}>
                {t('modal.changeEmail')}
              </Button>
              <Button type="button" variant="secondary" size="sm" loading={requestLink.isPending} disabled={cooldown > 0} onClick={resend}>
                {cooldown > 0 ? t('check.resendIn', { n: cooldown }) : t('check.resend')}
              </Button>
            </div>
          </form>
        )}
      </div>
    </div>
  )
}
