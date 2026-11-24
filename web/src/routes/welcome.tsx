import { useSuspenseQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, Redirect, useLocation } from 'wouter'
import { meQuery, useUpdateMe } from '../api/queries'
import { Button } from '../components/Button'
import { Input } from '../components/Field'
import { ArrowLeftIcon, BrandMark } from '../components/Icons'
import { useT } from '../i18n'
import { safeRedirect, useDocumentTitle, useSearchParams } from '../router'
import s from './auth.module.css'

export function Welcome() {
  const t = useT()
  const params = useSearchParams()
  const next = safeRedirect(params.redirect) ?? '/'
  const [, navigate] = useLocation()
  const { data: me } = useSuspenseQuery(meQuery)
  const [name, setName] = useState(me.user?.name ?? '')
  const update = useUpdateMe()
  useDocumentTitle(t('welcome.pageTitle'))

  if (!me.user) {
    return <Redirect to="/signin" replace />
  }

  const go = () => navigate(next)

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    update.mutate({ name }, { onSuccess: go })
  }

  return (
    <div className={s.shell}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={15} />
        <span>{t('common.allIdeas')}</span>
      </Link>

      <div className={s.card}>
        <div className={s.emblem} aria-hidden="true">
          <BrandMark size={20} />
        </div>
        <header className={s.head}>
          <h1 className={s.title}>{t('welcome.title')}</h1>
          <p className="lead">{t('welcome.lead')}</p>
        </header>

        <form className="stack" onSubmit={onSubmit}>
          <Input
            label={t('welcome.nameLabel')}
            placeholder={t('settings.namePlaceholder')}
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={50}
            error={update.error?.message}
            autoFocus
          />
          <div className="actions-end">
            <Button variant="ghost" onClick={go}>
              {t('welcome.skip')}
            </Button>
            <Button type="submit" loading={update.isPending}>
              {t('welcome.continue')}
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
