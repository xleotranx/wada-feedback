import { useSuspenseQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, Redirect, useLocation } from 'wouter'
import { meQuery, useUpdateMe } from '../api/queries'
import { Button } from '../components/Button'
import { Input } from '../components/Field'
import { ArrowLeftIcon, BrandMark } from '../components/Icons'
import { safeRedirect, useDocumentTitle, useSearchParams } from '../router'
import s from './auth.module.css'

export function Welcome() {
  const params = useSearchParams()
  const next = safeRedirect(params.redirect) ?? '/'
  const [, navigate] = useLocation()
  const { data: me } = useSuspenseQuery(meQuery)
  const [name, setName] = useState(me.user?.name ?? '')
  const update = useUpdateMe()
  useDocumentTitle('Your name')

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
        <span>All ideas</span>
      </Link>

      <div className={s.card}>
        <div className={s.emblem} aria-hidden="true">
          <BrandMark size={20} />
        </div>
        <header className={s.head}>
          <h1 className={s.title}>What should we call you?</h1>
          <p className="lead">This is shown next to your ideas and comments. Totally optional.</p>
        </header>

        <form className="stack" onSubmit={onSubmit}>
          <Input
            label="Your name (optional)"
            placeholder="e.g. Lan"
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={50}
            error={update.error?.message}
            autoFocus
          />
          <div className="actions-end">
            <Button variant="ghost" onClick={go}>
              Skip
            </Button>
            <Button type="submit" loading={update.isPending}>
              Continue
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
