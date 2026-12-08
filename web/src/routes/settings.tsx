import { useSuspenseQuery } from '@tanstack/react-query'
import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, Redirect, useLocation } from 'wouter'
import { meQuery, useLogoutAll, useUpdateMe } from '../api/queries'
import { Avatar } from '../components/Avatar'
import { Button, buttonClass } from '../components/Button'
import { Input } from '../components/Field'
import { ArrowLeftIcon, MonitorIcon, MoonIcon, SunIcon } from '../components/Icons'
import { LanguageSwitch } from '../components/LanguageSwitch'
import { toast } from '../components/Toast'
import { useT, type MessageKey } from '../i18n'
import { buildUrl, useDocumentTitle } from '../router'
import { useTheme, type ThemePreference } from '../theme'
import { useUnsavedChanges } from '../useUnsavedChanges'
import s from './settings.module.css'

const THEME_OPTIONS: Array<{ value: ThemePreference; label: MessageKey; icon: ReactNode }> = [
  { value: 'system', label: 'settings.themeSystem', icon: <MonitorIcon size={15} /> },
  { value: 'light', label: 'settings.themeLight', icon: <SunIcon size={15} /> },
  { value: 'dark', label: 'settings.themeDark', icon: <MoonIcon size={15} /> },
]
const normalizeName = (v: string) => v.trim().replace(/\s+/g, ' ')

export function Settings() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  const update = useUpdateMe(), logoutAll = useLogoutAll()
  const [, navigate] = useLocation()
  const { preference, setPreference } = useTheme()
  const user = me.user
  const [name, setName] = useState(user?.name ?? ''), [notify, setNotify] = useState(user?.notify ?? true)
  const [confirmLogoutAll, setConfirmLogoutAll] = useState(false)
  useDocumentTitle(t('settings.pageTitle'))
  const dirty = user !== null && (normalizeName(name) !== user.name || notify !== user.notify)
  useUnsavedChanges(dirty, t('common.unsavedLeave'))
  if (!user) return <Redirect to={buildUrl('/signin', { redirect: '/settings' })} replace />

  return (
    <div className={`${s.page} wide`}>
      <Link href="/" className="back"><ArrowLeftIcon size={14} />{t('common.allIdeas')}</Link>
      <header className="page-head"><h1>{t('settings.pageTitle')}</h1><p className="lead">{t('settings.lead')}</p></header>
      <div className={s.sections}>
        <section className={s.card} aria-labelledby="settings-profile">
          <div className={s.profileBar}>
            <Avatar name={name.trim() || user.email} size="md" isAdmin={user.isAdmin} />
            <div className={s.profileMeta}>
              <div className={s.profileNameRow}>
                <h2 id="settings-profile" className={s.profileName}>{name.trim() || t('settings.anonymous')}</h2>
                {user.isAdmin && <span className={s.roleBadge}>{t('settings.admin')}</span>}
                {user.isAdmin && <Link href="/admin/settings" className={s.workspaceLink}>{t('settings.workspace')}</Link>}
              </div>
              <p className="muted small">{user.email}</p>
            </div>
          </div>
          <form className="stack" onSubmit={(e: FormEvent) => {
            e.preventDefault()
            update.mutate({ name, notify }, { onSuccess: () => toast.info(t('settings.saved')), onError: (err) => toast.error(err.message) })
          }}>
            <Input label={t('settings.displayName')} placeholder={t('settings.namePlaceholder')} value={name} onChange={(e) => setName(e.target.value)}
              maxLength={50} hint={t('settings.nameHint')} error={update.error?.message} />
            <div className={s.divider} />
            <div className={s.subsection}>
              <h3 className={s.subheading}>{t('settings.notifications')}</h3>
              <label className={s.toggle}>
                <input type="checkbox" checked={notify} onChange={(e) => setNotify(e.target.checked)} />
                <span className={s.toggleText}><span>{t('settings.notifyLabel')}</span><span className="muted small">{t('settings.notifyHint', { email: user.email })}</span></span>
              </label>
            </div>
            <div className={s.saveRow}>
              <span className="small muted" role="status">{dirty ? t('settings.unsavedChanges') : null}</span>
              <Button type="submit" loading={update.isPending} disabled={!dirty}>{t('common.saveChanges')}</Button>
            </div>
          </form>
        </section>

        <section className={`${s.card} ${s.prefs}`} aria-labelledby="settings-preferences">
          <h2 id="settings-preferences" className={s.sectionTitle}>{t('settings.preferences')}</h2>
          <p className="muted small">{t('settings.preferencesHint')}</p>
          <div className={s.cardRow}>
            <div className={s.prefCopy}>
              <h3 id="settings-appearance" className={s.prefTitle}>{t('settings.appearance')}</h3>
              <p className="muted small">{t('settings.appearanceHint', { site: me.siteName || 'Feedback' })}</p>
            </div>
            <div className={s.segmented} role="radiogroup" aria-label={t('settings.theme')}>
              {THEME_OPTIONS.map((opt) => (
                <button key={opt.value} type="button" role="radio" aria-checked={preference === opt.value}
                  className={`${s.segment} ${preference === opt.value ? s.segmentActive : ''}`} onClick={() => setPreference(opt.value)}>
                  {opt.icon}<span>{t(opt.label)}</span>
                </button>
              ))}
            </div>
          </div>
          <div className={s.divider} />
          <div className={s.cardRow}>
            <div className={s.prefCopy}><h3 id="settings-language" className={s.prefTitle}>{t('settings.language')}</h3><p className="muted small">{t('settings.languageHint')}</p></div>
            <LanguageSwitch />
          </div>
        </section>

        <section className={s.card} aria-labelledby="settings-activity">
          <div className={s.cardRow}>
            <div className={s.prefCopy}>
              <h2 id="settings-activity" className={s.sectionTitle}>{t('settings.activity')}</h2>
              <p className="muted small">{t('settings.activityHint')}</p>
            </div>
            <Link href="/?mine=1" className={buttonClass('secondary')}>{t('settings.activityLink')}</Link>
          </div>
        </section>

        <section className={s.card} aria-labelledby="settings-sessions">
          <h2 id="settings-sessions" className={s.sectionTitle}>{t('settings.sessions')}</h2>
          <p className="muted small">{t('settings.sessionsHint')}</p>
          {confirmLogoutAll ? (
            <div className={s.confirm} role="group" aria-label={t('settings.signOutAll')}>
              <span className={s.confirmText}>{t('settings.signOutAllConfirm')}</span>
              <Button type="button" variant="danger" size="sm" loading={logoutAll.isPending}
                onClick={() => logoutAll.mutate(undefined, { onSuccess: () => navigate('/'), onError: (e) => toast.error(e.message) })}>
                {t('settings.signOutAll')}
              </Button>
              <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setConfirmLogoutAll(false)}>{t('common.cancel')}</Button>
            </div>
          ) : (
            <Button type="button" variant="secondary" onClick={() => setConfirmLogoutAll(true)}>{t('settings.signOutAll')}</Button>
          )}
        </section>
      </div>
    </div>
  )
}
