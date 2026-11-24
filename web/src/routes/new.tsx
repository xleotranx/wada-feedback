import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useState, type FormEvent } from 'react'
import { Link, Redirect, useLocation } from 'wouter'
import { meQuery, similarQuery, useCreatePost } from '../api/queries'
import { Button } from '../components/Button'
import { Input, Textarea } from '../components/Field'
import { ArrowLeftIcon, ChevronUpIcon, SparkleIcon } from '../components/Icons'
import { StatusBadge } from '../components/StatusBadge'
import { postParam } from '../components/text'
import { buildUrl, useDocumentTitle } from '../router'
import s from './new.module.css'

export function NewIdea() {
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
  useDocumentTitle('Share an idea')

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
        <span>All ideas</span>
      </Link>

      <header className="page-head">
        <h1>Share an idea</h1>
        <p className="lead">Thanks! We read every idea.</p>
      </header>

      <form className={`stack ${s.formCard}`} onSubmit={onSubmit}>
        <Input
          label="Title"
          placeholder="Short, clear summary"
          hint={title.trim() && title.trim().length < 5 ? 'At least 5 characters.' : 'e.g. Export reports to Excel'}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          minLength={5}
          maxLength={120}
          counter
          required
          autoFocus
        />

        {similar.length > 0 && (
          <aside className={s.similar} aria-label="Similar ideas already posted">
            <p className={s.heading}>
              <SparkleIcon size={14} className={s.headingIcon} />
              <span>Similar ideas already posted — want to vote on one instead?</span>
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
          label="Tell us more (optional)"
          placeholder="What are you trying to do, and how would this help?"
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
            Post idea
          </Button>
        </div>
      </form>
    </div>
  )
}
