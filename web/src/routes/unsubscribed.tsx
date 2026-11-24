import { Link } from 'wouter'
import { buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { useDocumentTitle, useSearchParams } from '../router'

/** Landing page for the one-click unsubscribe link in status emails. */
export function Unsubscribed() {
  const ok = useSearchParams().ok !== '0'
  useDocumentTitle(ok ? 'Unsubscribed' : 'Link expired')
  return (
    <EmptyState
      title={ok ? "You're unsubscribed." : 'That unsubscribe link is not valid.'}
      body={
        ok
          ? "No more update emails for ideas you voted on. You can turn them back on in settings."
          : 'Sign in and change your email preference in settings.'
      }
      action={
        <Link href="/settings" className={buttonClass('secondary')}>
          Email settings
        </Link>
      }
    />
  )
}
