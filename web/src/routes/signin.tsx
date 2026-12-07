import { useQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, useLocation } from 'wouter'
import { meQuery, useRequestLink } from '../api/queries'
import { Button } from '../components/Button'
import { Input } from '../components/Field'
import { ArrowLeftIcon, BrandMark } from '../components/Icons'
import { getLang, useT, type MessageKey } from '../i18n'
import { buildUrl, safeRedirect, useDocumentTitle, useSearchParams } from '../router'
import s from './auth.module.css'

export function signInTitle(intent: string | undefined): MessageKey {
  if (intent === 'idea') return 'signin.intentIdea'
  if (intent === 'vote') return 'signin.intentVote'
  if (intent === 'comment') return 'signin.intentComment'
  return 'signin.intentDefault'
}

export function SignIn() {
  const t = useT()
  const params = useSearchParams(), redirect = safeRedirect(params.redirect)
  const [, navigate] = useLocation()
  const [email, setEmail] = useState(params.email ?? '')
  const { data: me } = useQuery(meQuery)
  const requestLink = useRequestLink()
  useDocumentTitle(t(signInTitle(params.intent)))

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    requestLink.mutate({ email, redirect, lang: getLang() },
      { onSuccess: () => navigate(buildUrl('/signin/check', { email, redirect, intent: params.intent })) })
  }

  return (
    <div className={s.shell}>
      <Link href="/" className="back"><ArrowLeftIcon size={15} /><span>{t('common.allIdeas')}</span></Link>
      <div className={s.card}>
        <div className={s.emblem} aria-hidden="true"><BrandMark size={20} /></div>
        <header className={s.head}>
          <h1 className={s.title}>{t(signInTitle(params.intent))}</h1>
          <p className="lead">{me?.site?.privateBoard ? t('signin.privateLead') : t('signin.lead')}</p>
          {params.error === 'invalid_link' && <p className="error-text error-note" role="alert">{t('signin.expired')}</p>}
        </header>
        <form className="stack" onSubmit={onSubmit}>
          <Input label={t('signin.emailLabel')} type="email" autoComplete="email" placeholder={t('signin.emailPlaceholder')} value={email}
            onChange={(e) => { setEmail(e.target.value); if (requestLink.error) requestLink.reset() }}
            error={requestLink.error?.message} required autoFocus />
          <Button type="submit" block loading={requestLink.isPending} disabled={!email.trim()}>{t('signin.submit')}</Button>
        </form>
      </div>
    </div>
  )
}
