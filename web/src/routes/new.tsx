import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, redirect } from '@tanstack/react-router'
import { useEffect, useState, type FormEvent } from 'react'
import { meQuery, similarQuery, useCreatePost } from '../api/queries'
import { Button } from '../components/Button'
import { Input, Textarea } from '../components/Field'
import { StatusBadge } from '../components/StatusBadge'
import { postParam } from '../components/text'
import s from './new.module.css'

export const Route = createFileRoute('/new')({
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.ensureQueryData(meQuery)
    if (!me.user) throw redirect({ to: '/signin', search: { redirect: '/new' } })
  },
  component: NewIdea,
})

function NewIdea() {
  const navigate = Route.useNavigate()
  const create = useCreatePost()
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [debounced, setDebounced] = useState('')

  useEffect(() => {
    const t = setTimeout(() => setDebounced(title.trim()), 300)
    return () => clearTimeout(t)
  }, [title])

  const { data: similar = [] } = useQuery(similarQuery(debounced))

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    create.mutate(
      { title, body },
      {
        onSuccess: (p) => navigate({ to: '/p/$postId', params: { postId: postParam(p) } }),
      },
    )
  }

  return (
    <div>
      <Link to="/" className="back">
        ← All ideas
      </Link>

      <header className="page-head">
        <h1>Share an idea</h1>
        <p className="lead">Thanks! We read every idea.</p>
      </header>

      <form className={`stack ${s.form}`} onSubmit={onSubmit}>
        <Input
          label="Title"
          placeholder="Short, clear summary"
          hint="e.g. Export reports to Excel"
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
            <p className={s.heading}>Similar ideas already posted — want to vote on one of these instead?</p>
            <ul className={s.list}>
              {similar.map((p) => (
                <li key={p.id} className={s.item}>
                  <div className={s.itemMain}>
                    <span className={s.votes}>▲ {p.votes}</span>
                    <Link to="/p/$postId" params={{ postId: postParam(p) }}>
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
