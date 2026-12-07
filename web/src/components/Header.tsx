import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { Link, useLocation, useSearch } from 'wouter'
import { meQuery, notificationsQuery, useLogout } from '../api/queries'
import { useT } from '../i18n'
import { buildUrl } from '../router'
import { useTheme } from '../theme'
import { Avatar } from './Avatar'
import { Button } from './Button'
import { BellIcon, BrandMark, ChevronDownIcon, MoonIcon, MoreIcon, SunIcon } from './Icons'
import { LanguageSwitch } from './LanguageSwitch'
import { toast } from './Toast'
import s from './Header.module.css'

export function Header() {
  const t = useT()
  const { data: me } = useQuery(meQuery)
  const logout = useLogout()
  const [location] = useLocation()
  const search = useSearch()
  const { resolved: theme, toggle: toggleTheme } = useTheme()
  const accountRef = useRef<HTMLDetailsElement>(null)
  const moreRef = useRef<HTMLDetailsElement>(null)
  const user = me?.user
  const returnTo = search ? `${location}?${search}` : location
  const signInHref = buildUrl('/signin', {
    redirect: location === '/signin' || location === '/signin/check' ? undefined : returnTo,
  })
  const { data: notes } = useInfiniteQuery({
    ...notificationsQuery,
    enabled: Boolean(user),
    refetchInterval: 60_000,
  })
  const unread = notes?.pages[0]?.unread ?? 0

  const active = (path: string) => (location === path ? 'active' : undefined)

  // The popovers behave like menus: light-dismiss and Escape close them.
  useEffect(() => {
    const menus = [accountRef, moreRef]
    function onPointerDown(e: PointerEvent) {
      for (const ref of menus) {
        const el = ref.current
        if (el?.open && !el.contains(e.target as Node)) el.open = false
      }
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key !== 'Escape') return
      for (const ref of menus) {
        const el = ref.current
        if (!el?.open) continue
        el.open = false
        el.querySelector('summary')?.focus()
      }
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
    if (moreRef.current) moreRef.current.open = false
  }, [location])

  function closeAccount() {
    if (accountRef.current) accountRef.current.open = false
  }

  return (
    <header className={s.header}>
      <div className={`container ${s.inner}`}>
        <Link href="/" className={s.brand}>
          {me?.site?.logoUrl ? (
            <img src={me.site.logoUrl} alt="" className={s.logo} />
          ) : (
            <BrandMark size={20} className={s.brandMark} />
          )}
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
              href={signInHref}
              className={s.signInLink}
              data-status={active('/signin')}
              aria-current={location === '/signin' ? 'page' : undefined}
            >
              {t('common.signIn')}
            </Link>
          )}

          {/* Desktop: inline. Phones: tucked into the "more" menu so the bar stays one row. */}
          <div className={s.prefs}>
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
          </div>

          {user && (
            <Link
              href="/notifications"
              className={s.bell}
              aria-label={
                unread
                  ? t('header.notificationsUnread', { n: unread })
                  : t('header.notifications')
              }
              title={t('header.notifications')}
              aria-current={location === '/notifications' ? 'page' : undefined}
            >
              <BellIcon size={16} />
              {unread > 0 && (
                <span className={s.bellBadge} aria-hidden="true">
                  {unread > 9 ? '9+' : unread}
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
                    href="/?mine=1"
                    className={s.accountItem}
                    onClick={closeAccount}
                  >
                    {t('header.myIdeas')}
                  </Link>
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
          <details className={s.more} ref={moreRef}>
            <summary className={s.moreTrigger} aria-label={t('header.moreMenu')} title={t('header.moreMenu')}>
              <MoreIcon size={18} />
            </summary>
            <div className={s.accountPanel}>
              <div className={s.morePrefs}>
                <span className={s.moreLabel}>{t('settings.language')}</span>
                <LanguageSwitch compact />
              </div>
              <div className={s.accountItems}>
                <button type="button" className={s.accountItem} onClick={toggleTheme}>
                  {theme === 'dark' ? <SunIcon size={15} /> : <MoonIcon size={15} />}
                  <span>{theme === 'dark' ? t('header.themeLight') : t('header.themeDark')}</span>
                </button>
              </div>
            </div>
          </details>
        </nav>
      </div>
    </header>
  )
}
