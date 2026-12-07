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
  const accountRef = useRef<HTMLDetailsElement>(null), moreRef = useRef<HTMLDetailsElement>(null)
  const user = me?.user
  const signInHref = buildUrl('/signin', { redirect: location === '/signin' || location === '/signin/check' ? undefined : search ? `${location}?${search}` : location })
  const { data: notes } = useInfiniteQuery({ ...notificationsQuery, enabled: Boolean(user), refetchInterval: 60_000 })
  const unread = notes?.pages[0]?.unread ?? 0
  const active = (path: string) => (location === path ? 'active' : undefined)
  const themeLabel = theme === 'dark' ? t('header.themeLight') : t('header.themeDark')

  useEffect(() => {
    const menus = [accountRef, moreRef]
    const onPointerDown = (e: PointerEvent) => menus.forEach((r) => { if (r.current?.open && !r.current.contains(e.target as Node)) r.current.open = false })
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      menus.forEach((r) => { if (r.current?.open) { r.current.open = false; r.current.querySelector('summary')?.focus() } })
    }
    document.addEventListener('pointerdown', onPointerDown); document.addEventListener('keydown', onKeyDown)
    return () => { document.removeEventListener('pointerdown', onPointerDown); document.removeEventListener('keydown', onKeyDown) }
  }, [])
  useEffect(() => {
    if (accountRef.current) accountRef.current.open = false
    if (moreRef.current) moreRef.current.open = false
  }, [location])

  const closeAccount = () => { if (accountRef.current) accountRef.current.open = false }

  return (
    <header className={s.header}>
      <div className={`container ${s.inner}`}>
        <Link href="/" className={s.brand}>
          {me?.site?.logoUrl ? <img src={me.site.logoUrl} alt="" className={s.logo} /> : <BrandMark size={20} className={s.brandMark} />}
          <span>{me?.siteName || 'Feedback'}</span>
        </Link>
        <nav className={s.nav} aria-label={t('header.mainNav')}>
          <div className={s.links}>
            {([['/', 'common.ideas'], ['/roadmap', 'common.roadmap'], ['/changelog', 'common.changelog']] as const).map(([href, label]) => (
              <Link key={href} href={href} className={s.link} data-status={active(href)} aria-current={location === href ? 'page' : undefined}>{t(label)}</Link>
            ))}
          </div>
          {!user && <Link href={signInHref} className={s.signInLink} data-status={active('/signin')} aria-current={location === '/signin' ? 'page' : undefined}>{t('common.signIn')}</Link>}
          <div className={s.prefs}>
            <LanguageSwitch compact />
            <Button variant="ghost" iconOnly onClick={toggleTheme} aria-label={themeLabel} title={themeLabel}>
              {theme === 'dark' ? <SunIcon size={16} /> : <MoonIcon size={16} />}
            </Button>
          </div>
          {user && (
            <Link href="/notifications" className={s.bell} aria-label={unread ? t('header.notificationsUnread', { n: unread }) : t('header.notifications')}
              title={t('header.notifications')} aria-current={location === '/notifications' ? 'page' : undefined}>
              <BellIcon size={16} />
              {unread > 0 && <span className={s.bellBadge} aria-hidden="true">{unread > 9 ? '9+' : unread}</span>}
            </Link>
          )}
          {user && (
            <details className={s.account} ref={accountRef}>
              <summary className={s.accountTrigger} aria-label={t('header.accountMenu')} title={t('header.accountMenu')}>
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
                  {user.isAdmin && <Link href="/admin" className={s.accountItem} aria-current={location === '/admin' || location.startsWith('/admin/') ? 'page' : undefined} onClick={closeAccount}>{t('common.admin')}</Link>}
                  <Link href="/?mine=1" className={s.accountItem} onClick={closeAccount}>{t('header.myIdeas')}</Link>
                  <Link href="/settings" className={s.accountItem} aria-current={location === '/settings' ? 'page' : undefined} onClick={closeAccount}>{t('common.settings')}</Link>
                  <button type="button" className={s.accountItem} onClick={() => { closeAccount(); logout.mutate(undefined, { onError: (e) => toast.error(e.message) }) }}>{t('common.signOut')}</button>
                </div>
              </div>
            </details>
          )}
          <details className={s.more} ref={moreRef}>
            <summary className={s.moreTrigger} aria-label={t('header.moreMenu')} title={t('header.moreMenu')}><MoreIcon size={18} /></summary>
            <div className={s.accountPanel}>
              <div className={s.morePrefs}><span className={s.moreLabel}>{t('settings.language')}</span><LanguageSwitch compact /></div>
              <div className={s.accountItems}>
                <button type="button" className={s.accountItem} onClick={toggleTheme}>
                  {theme === 'dark' ? <SunIcon size={15} /> : <MoonIcon size={15} />}<span>{themeLabel}</span>
                </button>
              </div>
            </div>
          </details>
        </nav>
      </div>
    </header>
  )
}
