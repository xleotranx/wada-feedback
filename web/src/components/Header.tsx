import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { Link, useLocation } from 'wouter'
import { meQuery, notificationsQuery, useLogout } from '../api/queries'
import { useT } from '../i18n'
import { useTheme } from '../theme'
import { Avatar } from './Avatar'
import { Button } from './Button'
import { BellIcon, BrandMark, ChevronDownIcon, MoonIcon, SunIcon } from './Icons'
import { LanguageSwitch } from './LanguageSwitch'
import { toast } from './Toast'
import s from './Header.module.css'

export function Header() {
  const t = useT()
  const { data: me } = useQuery(meQuery)
  const logout = useLogout()
  const [location] = useLocation()
  const { resolved: theme, toggle: toggleTheme } = useTheme()
  const accountRef = useRef<HTMLDetailsElement>(null)
  const user = me?.user
  const { data: notes } = useQuery({
    ...notificationsQuery,
    enabled: Boolean(user),
    refetchInterval: 60_000,
  })

  const active = (path: string) => (location === path ? 'active' : undefined)

  // The account popover behaves like a menu: light-dismiss and Escape close it.
  useEffect(() => {
    function onPointerDown(e: PointerEvent) {
      const el = accountRef.current
      if (el?.open && !el.contains(e.target as Node)) el.open = false
    }
    function onKeyDown(e: KeyboardEvent) {
      const el = accountRef.current
      if (e.key !== 'Escape' || !el?.open) return
      el.open = false
      el.querySelector('summary')?.focus()
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [])

  // Navigations can come from the browser chrome, not only from the menu items.
  useEffect(() => {
    if (accountRef.current) accountRef.current.open = false
  }, [location])

  function closeAccount() {
    if (accountRef.current) accountRef.current.open = false
  }

  return (
    <header className={s.header}>
      <div className={`container ${s.inner}`}>
        <Link href="/" className={s.brand}>
          <BrandMark size={20} className={s.brandMark} />
          <span>{me?.siteName || 'Feedback'}</span>
        </Link>
        <nav className={s.nav} aria-label={t('header.mainNav')}>
          <div className={s.links}>
            <Link
              href="/"
              className={s.link}
              data-status={active('/')}
              aria-current={location === '/' ? 'page' : undefined}
            >
              {t('common.ideas')}
            </Link>
            <Link
              href="/roadmap"
              className={s.link}
              data-status={active('/roadmap')}
              aria-current={location === '/roadmap' ? 'page' : undefined}
            >
              {t('common.roadmap')}
            </Link>
            <Link
              href="/changelog"
              className={s.link}
              data-status={active('/changelog')}
              aria-current={location === '/changelog' ? 'page' : undefined}
            >
              {t('common.changelog')}
            </Link>
          </div>

          {!user && (
            <Link
              href="/signin"
              className={s.signInLink}
              data-status={active('/signin')}
              aria-current={location === '/signin' ? 'page' : undefined}
            >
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

          {user && (
            <Link
              href="/notifications"
              className={s.bell}
              aria-label={
                notes?.unread
                  ? t('header.notificationsUnread', { n: notes.unread })
                  : t('header.notifications')
              }
              title={t('header.notifications')}
              aria-current={location === '/notifications' ? 'page' : undefined}
            >
              <BellIcon size={16} />
              {Boolean(notes?.unread) && (
                <span className={s.bellBadge} aria-hidden="true">
                  {notes!.unread > 9 ? '9+' : notes!.unread}
                </span>
              )}
            </Link>
          )}

          {user && (
            <details className={s.account} ref={accountRef}>
              <summary
                className={s.accountTrigger}
                aria-label={t('header.accountMenu')}
                title={t('header.accountMenu')}
              >
                <Avatar name={user.name || user.email} size="sm" isAdmin={user.isAdmin} />
                <ChevronDownIcon size={11} className={s.accountChevron} />
              </summary>
              <div className={s.accountPanel}>
                <div className={s.accountIdentity}>
                  <Avatar name={user.name || user.email} size="sm" isAdmin={user.isAdmin} />
                  <div className={s.accountWho}>
                    <span className={s.accountName}>{user.name || user.email}</span>
                    {user.name && <span className={s.accountEmail}>{user.email}</span>}
                  </div>
                </div>
                <div className={s.accountItems}>
                  {user.isAdmin && (
                    <Link
                      href="/admin"
                      className={s.accountItem}
                      aria-current={location === '/admin' || location.startsWith('/admin/') ? 'page' : undefined}
                      onClick={closeAccount}
                    >
                      {t('common.admin')}
                    </Link>
                  )}
                  <Link
                    href="/settings"
                    className={s.accountItem}
                    aria-current={location === '/settings' ? 'page' : undefined}
                    onClick={closeAccount}
                  >
                    {t('common.settings')}
                  </Link>
                  <button
                    type="button"
                    className={s.accountItem}
                    onClick={() => {
                      closeAccount()
                      logout.mutate(undefined, { onError: (e) => toast.error(e.message) })
                    }}
                  >
                    {t('common.signOut')}
                  </button>
                </div>
              </div>
            </details>
          )}
        </nav>
      </div>
    </header>
  )
}
