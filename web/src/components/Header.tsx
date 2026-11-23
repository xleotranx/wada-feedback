import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { meQuery, useLogout } from '../api/queries'
import { Button } from './Button'
import s from './Header.module.css'

export function Header() {
  const { data: me } = useQuery(meQuery)
  const logout = useLogout()
  const user = me?.user
  return (
    <header className={s.header}>
      <div className={`container ${s.inner}`}>
        <Link to="/" className={s.brand}>
          {me?.siteName || 'Feedback'}
        </Link>
        <nav className={s.nav} aria-label="Main">
          <Link to="/" activeOptions={{ exact: true }} className={s.link}>
            Ideas
          </Link>
          <Link to="/roadmap" className={s.link}>
            Roadmap
          </Link>
          {user ? (
            <>
              <Link to="/welcome" className={s.link} title={user.email}>
                <span className={s.userLabel}>{user.name || user.email}</span>
              </Link>
              <Button variant="ghost" size="sm" onClick={() => logout.mutate()}>
                Sign out
              </Button>
            </>
          ) : (
            <Link to="/signin" className={s.link}>
              Sign in
            </Link>
          )}
        </nav>
      </div>
    </header>
  )
}
