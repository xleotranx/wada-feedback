import { useSuspenseQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, Redirect } from 'wouter'
import { meQuery, useUpdateMe } from '../api/queries'
import { Button } from '../components/Button'
import { Input } from '../components/Field'
import { toast } from '../components/Toast'
import { buildUrl, useDocumentTitle } from '../router'
import auth from './auth.module.css'
import s from './settings.module.css'

export function Settings() {
  const { data: me } = useSuspenseQuery(meQuery)
  const update = useUpdateMe()
  const user = me.user
  const [name, setName] = useState(user?.name ?? '')
  const [notify, setNotify] = useState(user?.notify ?? true)
  useDocumentTitle('Settings')

  if (!user) {
    return <Redirect to={buildUrl('/signin', { redirect: '/settings' })} replace />
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    update.mutate({ name, notify }, { onSuccess: () => toast.info('Settings saved.') })
  }

  return (
    <div className={auth.shell}>
      <Link href="/" className="back">
        All ideas
      </Link>
      <div className={auth.card}>
        <header className={auth.head}>
          <h1 className={auth.title}>Settings</h1>
          <p className="muted small">Signed in as {user.email}</p>
        </header>
        <form className="stack" onSubmit={onSubmit}>
          <Input
            label="Display name"
            placeholder="e.g. Lan"
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={50}
            hint="Shown next to your ideas and comments."
            error={update.error?.message}
          />
          <label className={s.check}>
            <input type="checkbox" checked={notify} onChange={(e) => setNotify(e.target.checked)} />
            <span>
              <span>Email me when an idea I follow changes status</span>
              <span className="muted small">Sent to {user.email}. Turn it off here or from the link in any of those emails.</span>
            </span>
          </label>
          <div className="actions-end">
            <Button type="submit" loading={update.isPending}>
              Save
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
