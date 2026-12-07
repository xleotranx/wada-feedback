import { Link, useLocation } from 'wouter'
import { useT, type MessageKey } from '../i18n'
import s from './AdminTabs.module.css'

const TABS: Array<{ href: string; label: MessageKey }> = [
  { href: '/admin', label: 'triage.pageTitle' },
  { href: '/admin/insights', label: 'insights.pageTitle' },
  { href: '/admin/settings', label: 'adminConsole.pageTitle' },
]

/** The destinations in the admin area, shown on every admin page. */
export function AdminTabs() {
  const t = useT()
  const [location] = useLocation()

  return (
    <nav className={s.tabs} aria-label={t('adminConsole.tabs')}>
      {TABS.map((tab) => {
        const active = location === tab.href
        return (
          <Link
            key={tab.href}
            href={tab.href}
            className={`${s.tab} ${active ? s.active : ''}`}
            aria-current={active ? 'page' : undefined}
          >
            {t(tab.label)}
          </Link>
        )
      })}
    </nav>
  )
}
