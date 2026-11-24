import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useState, type FormEvent } from 'react'
import { Link, Redirect, useLocation } from 'wouter'
import { meQuery, similarQuery, useCreatePost } from '../api/queries'
import { Button } from '../components/Button'
import { Input, Textarea } from '../components/Field'
import { ArrowLeftIcon, ChevronUpIcon, SparkleIcon } from '../components/Icons'
import { StatusBadge } from '../components/StatusBadge'
import { postParam } from '../components/text'
import { useT } from '../i18n'
import { buildUrl, useDocumentTitle } from '../router'
import s from './new.module.css'

export function NewIdea() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  const [, navigate] = useLocation()
  const create = useCreatePost()
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [debounced, setDebounced] = useState('')

  useEffect(() => {
    const t = setTimeout(() => setDebounced(title.trim()), 300)
    return () => clearTimeout(t)
  }, [title])

  const { data: similar = [] } = useQuery(similarQuery(debounced))
  useDocumentTitle(t('new.pageTitle'))

  if (!me.user) {
    return <Redirect to={buildUrl('/signin', { redirect: '/new', intent: 'idea' })} replace />
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    create.mutate(
      { title, body },
      {
        onSuccess: (p) => navigate(`/p/${postParam(p)}`),
      },
    )
  }

  return (
    <div className={s.wrap}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={15} />
        <span>{t('common.allIdeas')}</span>
      </Link>

      <header className="page-head">
        <h1>{t('new.pageTitle')}</h1>
        <p className="lead">{t('new.lead')}</p>
      </header>

      <form className={`stack ${s.formCard}`} onSubmit={onSubmit}>
        <Input
          label={t('new.titleLabel')}
          placeholder={t('new.titlePlaceholder')}
          hint={
            title.trim() && title.trim().length < 5 ? t('new.titleMin') : t('new.titleHint')
          }
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          minLength={5}
          maxLength={120}
          counter
          required
          autoFocus
        />

        {similar.length > 0 && (
          <aside className={s.similar} aria-label={t('new.similarAria')}>
            <p className={s.heading}>
              <SparkleIcon size={14} className={s.headingIcon} />
              <span>{t('new.similarNote')}</span>
            </p>
            <ul className={s.list}>
              {similar.map((p) => (
                <li key={p.id} className={s.item}>
                  <div className={s.itemMain}>
                    <span className={s.votes}>
                      <ChevronUpIcon size={12} />
                      <span>{p.votes}</span>
                    </span>
                    <Link href={`/p/${postParam(p)}`} className={s.itemLink}>
                      {p.title}
                    </Link>
                  </div>
                  <StatusBadge status={p.status} />
                </li>
              ))}
            </ul>
          </aside>
        )}

        <Textarea
          label={t('new.bodyLabel')}
          placeholder={t('new.bodyPlaceholder')}
          value={body}
          onChange={(e) => setBody(e.target.value)}
          maxLength={5000}
          counter
        />

        {create.error && (
          <p className="error-text" role="alert">
            {create.error.message}
          </p>
        )}

        <div className={s.actions}>
          <Button type="submit" loading={create.isPending} disabled={title.trim().length < 5}>
            {t('new.submit')}
          </Button>
        </div>
      </form>
    </div>
  )
}
