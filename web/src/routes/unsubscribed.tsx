import { Link } from 'wouter'
import { buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { useT } from '../i18n'
import { useDocumentTitle, useSearchParams } from '../router'

/** Landing page for the one-click unsubscribe link in status emails. */
export function Unsubscribed() {
  const t = useT()
  const ok = useSearchParams().ok !== '0'
  useDocumentTitle(t(ok ? 'unsub.pageTitleOk' : 'unsub.pageTitleInvalid'))
  return (
    <EmptyState
      title={t(ok ? 'unsub.okTitle' : 'unsub.badTitle')}
      body={t(ok ? 'unsub.okBody' : 'unsub.badBody')}
      action={
        <Link href="/settings" className={buttonClass('secondary')}>
          {t('unsub.action')}
        </Link>
      }
    />
  )
}
