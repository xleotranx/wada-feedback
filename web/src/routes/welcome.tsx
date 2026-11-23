import { useSuspenseQuery } from '@tanstack/react-query'
import { createFileRoute, redirect, useRouter } from '@tanstack/react-router'
import { useState, type FormEvent } from 'react'
import { meQuery, useUpdateMe } from '../api/queries'
import { Button } from '../components/Button'
import { Input } from '../components/Field'

export const Route = createFileRoute('/welcome')({
  validateSearch: (raw: Record<string, unknown>): { redirect?: string } => ({
    redirect: typeof raw.redirect === 'string' && raw.redirect.startsWith('/') ? raw.redirect : undefined,
  }),
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.ensureQueryData(meQuery)
    if (!me.user) throw redirect({ to: '/signin' })
  },
  component: Welcome,
})

function Welcome() {
  const { redirect: next = '/' } = Route.useSearch()
  const router = useRouter()
  const { data: me } = useSuspenseQuery(meQuery)
  const [name, setName] = useState(me.user?.name ?? '')
  const update = useUpdateMe()

  const go = () => router.history.push(next)

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    update.mutate(name, { onSuccess: go })
  }

  return (
    <div className="narrow">
      <header className="page-head">
        <h1>What should we call you?</h1>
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
  )
}
