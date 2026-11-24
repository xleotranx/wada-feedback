import { useQuery } from '@tanstack/react-query'
import { Link, useLocation } from 'wouter'
import { meQuery, useLogout } from '../api/queries'
import { useTheme } from '../theme'
import { Avatar } from './Avatar'
import { Button } from './Button'
import { BrandMark, MoonIcon, SunIcon } from './Icons'
import { toast } from './Toast'
import s from './Header.module.css'

export function Header() {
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
        <nav className={s.nav} aria-label="Main">
          <div className={s.links}>
            <Link href="/" className={s.link} data-status={active('/')}>
              Ideas
            </Link>
            <Link href="/roadmap" className={s.link} data-status={active('/roadmap')}>
              Roadmap
            </Link>
          </div>
          <span className={s.sep} aria-hidden="true" />
          {user ? (
            <div className={s.userGroup}>
              <Link
                href="/settings"
                className={`${s.link} ${s.userLink}`}
                data-status={active('/settings')}
                title={`Your settings — ${user.email}`}
              >
                <Avatar name={user.name || user.email} size="sm" isAdmin={user.isAdmin} />
                <span className={s.userLabel}>{user.name || user.email}</span>
              </Link>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => logout.mutate(undefined, { onError: (e) => toast.error(e.message) })}
              >
                Sign out
              </Button>
            </div>
          ) : (
            <Link href="/signin" className={s.signInLink} data-status={active('/signin')}>
              Sign in
            </Link>
          )}
          <Button
            variant="ghost"
            iconOnly
            onClick={toggleTheme}
            aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
            title={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
          >
            {theme === 'dark' ? <SunIcon size={16} /> : <MoonIcon size={16} />}
          </Button>
        </nav>
      </div>
    </header>
  )
}
