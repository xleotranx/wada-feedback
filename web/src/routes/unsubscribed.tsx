import { useState } from 'react'
import { Link } from 'wouter'
import { api } from '../api/client'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { useT } from '../i18n'
import { parseFragment, useDocumentTitle } from '../router'

type State = 'confirm' | 'sending' | 'ok' | 'error'

/** Confirmation page for the unsubscribe link in status emails. The link only
 *  carries credentials in the fragment, and nothing happens until this POST. */
export function Unsubscribed() {
  const t = useT()
  const [creds] = useState(() => parseFragment(window.location.hash))
  const user = Number(creds.u)
  const token = creds.token || ''
  const [state, setState] = useState<State>(user > 0 && token ? 'confirm' : 'error')
  useDocumentTitle(t(state === 'ok' ? 'unsub.pageTitleOk' : state === 'confirm' ? 'unsub.pageTitleConfirm' : 'unsub.pageTitleInvalid'))

  const confirm = () => {
    setState('sending')
    api
      .post('/unsubscribe', { u: user, token })
      .then(() => setState('ok'))
      .catch(() => setState('error'))
  }

  if (state === 'confirm') {
    return (
      <EmptyState
        title={t('unsub.confirmTitle')}
        body={t('unsub.confirmBody')}
        action={
          <>
            <Button variant="danger" onClick={confirm}>
              {t('unsub.confirm')}
            </Button>
            <Link href="/settings" className={buttonClass('secondary')}>
              {t('unsub.action')}
            </Link>
          </>
        }
      />
    )
  }

  const ok = state === 'ok'
  return (
    <EmptyState
      title={t(ok ? 'unsub.okTitle' : state === 'sending' ? 'common.loading' : 'unsub.badTitle')}
      body={t(ok ? 'unsub.okBody' : 'unsub.badBody')}
      action={
        <Link href="/settings" className={buttonClass('secondary')}>
          {t('unsub.action')}
        </Link>
      }
    />
  )
}
