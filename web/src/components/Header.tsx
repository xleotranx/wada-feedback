import { useQuery } from '@tanstack/react-query'
import { Link, useLocation } from 'wouter'
import { meQuery, useLogout } from '../api/queries'
import { useT } from '../i18n'
import { useTheme } from '../theme'
import { Avatar } from './Avatar'
import { Button } from './Button'
import { BrandMark, MoonIcon, SunIcon } from './Icons'
import { LanguageSwitch } from './LanguageSwitch'
import { toast } from './Toast'
import s from './Header.module.css'

export function Header() {
  const t = useT()
  const { data: me } = useQuery(meQuery)
  const logout = useLogout()
  const [location] = useLocation()
  const { resolved: theme, toggle: toggleTheme } = useTheme()
  const user = me?.user

  const active = (path: string) => (location === path ? 'active' : undefined)

  return (
    <header className={s.header}>
      <div className={`container ${s.inner}`}>
        <Link href="/" className={s.brand}>
          <BrandMark size={20} className={s.brandMark} />
          <span>{me?.siteName || 'Feedback'}</span>
        </Link>
        <nav className={s.nav} aria-label={t('header.mainNav')}>
          <div className={s.links}>
            <Link href="/" className={s.link} data-status={active('/')}>
              {t('common.ideas')}
            </Link>
            <Link href="/roadmap" className={s.link} data-status={active('/roadmap')}>
              {t('common.roadmap')}
            </Link>
            {user?.isAdmin && (
              <Link href="/admin" className={s.link} data-status={active('/admin')}>
                {t('common.admin')}
              </Link>
            )}
          </div>
          <span className={s.sep} aria-hidden="true" />
          {user ? (
            <div className={s.userGroup}>
              <Link
                href="/settings"
                className={`${s.link} ${s.userLink}`}
                data-status={active('/settings')}
                title={t('header.settingsFor', { email: user.email })}
              >
                <Avatar name={user.name || user.email} size="sm" isAdmin={user.isAdmin} />
                <span className={s.userLabel}>{user.name || user.email}</span>
              </Link>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => logout.mutate(undefined, { onError: (e) => toast.error(e.message) })}
              >
                {t('common.signOut')}
              </Button>
            </div>
          ) : (
            <Link href="/signin" className={s.signInLink} data-status={active('/signin')}>
              {t('common.signIn')}
            </Link>
          )}
          <LanguageSwitch compact />
          <Button
            variant="ghost"
            iconOnly
            onClick={toggleTheme}
            aria-label={theme === 'dark' ? t('header.themeLight') : t('header.themeDark')}
            title={theme === 'dark' ? t('header.themeLight') : t('header.themeDark')}
          >
            {theme === 'dark' ? <SunIcon size={16} /> : <MoonIcon size={16} />}
          </Button>
        </nav>
      </div>
    </header>
  )
}
