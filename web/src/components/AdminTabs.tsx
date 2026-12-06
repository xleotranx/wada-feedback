import { Link, useLocation } from 'wouter'
import { useT } from '../i18n'
import s from './AdminTabs.module.css'

/** The two real destinations in the admin area, shown on both pages. */
export function AdminTabs() {
  const t = useT()
  const [location] = useLocation()
  const triage = location === '/admin'
  const workspace = location === '/admin/settings'

  return (
    <nav className={s.tabs} aria-label={t('adminConsole.tabs')}>
      <Link
        href="/admin"
        className={`${s.tab} ${triage ? s.active : ''}`}
        aria-current={triage ? 'page' : undefined}
      >
        {t('triage.pageTitle')}
      </Link>
      <Link
        href="/admin/settings"
        className={`${s.tab} ${workspace ? s.active : ''}`}
        aria-current={workspace ? 'page' : undefined}
      >
        {t('adminConsole.pageTitle')}
      </Link>
    </nav>
  )
}
