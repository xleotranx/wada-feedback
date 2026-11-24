import { useQuery } from '@tanstack/react-query'
import { Link, useLocation } from 'wouter'
import { meQuery, useLogout } from '../api/queries'
import { Button } from './Button'
import s from './Header.module.css'

export function Header() {
  const { data: me } = useQuery(meQuery)
  const logout = useLogout()
  const [location] = useLocation()
  const user = me?.user

  const active = (path: string) => (location === path ? 'active' : undefined)

  return (
    <header className={s.header}>
      <div className={`container ${s.inner}`}>
        <Link href="/" className={s.brand}>
          {me?.siteName || 'Feedback'}
        </Link>
        <nav className={s.nav} aria-label="Main">
          <Link href="/" className={s.link} data-status={active('/')}>
            Ideas
          </Link>
          <Link href="/roadmap" className={s.link} data-status={active('/roadmap')}>
            Roadmap
          </Link>
          {user ? (
            <>
              <Link href="/welcome" className={s.link} data-status={active('/welcome')} title={user.email}>
                <span className={s.userLabel}>{user.name || user.email}</span>
              </Link>
              <Button variant="ghost" size="sm" onClick={() => logout.mutate()}>
                Sign out
              </Button>
            </>
          ) : (
            <Link href="/signin" className={s.link} data-status={active('/signin')}>
              Sign in
            </Link>
          )}
        </nav>
      </div>
    </header>
  )
}
