import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, Redirect, useLocation } from 'wouter'
import { activityQuery, meQuery, useLogoutAll, useUpdateMe } from '../api/queries'
import { Avatar } from '../components/Avatar'
import { Button, buttonClass } from '../components/Button'
import { Input } from '../components/Field'
import { ArrowLeftIcon, MonitorIcon, MoonIcon, SunIcon } from '../components/Icons'
import { PostRow } from '../components/PostRow'
import { LanguageSwitch } from '../components/LanguageSwitch'
import { toast } from '../components/Toast'
import { useT, type MessageKey } from '../i18n'
import { buildUrl, useDocumentTitle } from '../router'
import { useTheme, type ThemePreference } from '../theme'
import { useUnsavedChanges } from '../useUnsavedChanges'
import s from './settings.module.css'

type ActivityTab = 'submitted' | 'voted'

// Keep in sync with activityLimit in internal/service/posts.go.
const ACTIVITY_LIMIT = 50

const THEME_OPTIONS: Array<{ value: ThemePreference; label: MessageKey; icon: ReactNode }> = [
  { value: 'system', label: 'settings.themeSystem', icon: <MonitorIcon size={15} /> },
  { value: 'light', label: 'settings.themeLight', icon: <SunIcon size={15} /> },
  { value: 'dark', label: 'settings.themeDark', icon: <MoonIcon size={15} /> },
]

// The server runs names through cleanLine (trim + collapse whitespace), so compare
// against that same shape or a saved "Lan  Pham" still looks dirty as "Lan Pham".
const normalizeName = (value: string) => value.trim().replace(/\s+/g, ' ')

// Language names stay in their own language, never translated.
export function Settings() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  const update = useUpdateMe()
  const logoutAll = useLogoutAll()
  const [, navigate] = useLocation()
  const { preference, setPreference } = useTheme()
  const user = me.user
  const [name, setName] = useState(user?.name ?? '')
  const [notify, setNotify] = useState(user?.notify ?? true)
  const [tab, setTab] = useState<ActivityTab>('submitted')
  const activity = useQuery({ ...activityQuery, enabled: Boolean(user) })
  useDocumentTitle(t('settings.pageTitle'))
  const dirty = user !== null && (normalizeName(name) !== user.name || notify !== user.notify)
  useUnsavedChanges(dirty, t('common.unsavedLeave'))

  if (!user) {
    return <Redirect to={buildUrl('/signin', { redirect: '/settings' })} replace />
  }

  const previewName = name.trim() || user.email
  const submitted = activity.data?.submitted ?? []
  const voted = activity.data?.voted ?? []
  const activePosts = tab === 'submitted' ? submitted : voted

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    update.mutate(
      { name, notify },
      {
        onSuccess: () => toast.info(t('settings.saved')),
        onError: (err) => toast.error(err.message),
      },
    )
  }

  return (
    <div className={`${s.page} wide`}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={14} />
        {t('common.allIdeas')}
      </Link>

      <header className="page-head">
        <h1>{t('settings.pageTitle')}</h1>
        <p className="lead">{t('settings.lead')}</p>
      </header>

      <div className={s.sections}>
        <section className={s.card} aria-labelledby="settings-profile">
          <div className={s.profileBar}>
            <Avatar name={previewName} size="md" isAdmin={user.isAdmin} />
            <div className={s.profileMeta}>
              <div className={s.profileNameRow}>
                <h2 id="settings-profile" className={s.profileName}>
                  {name.trim() || t('settings.anonymous')}
                </h2>
                {user.isAdmin && <span className={s.roleBadge}>{t('settings.admin')}</span>}
                {user.isAdmin && (
                  <Link href="/admin/settings" className={s.workspaceLink}>
                    {t('settings.workspace')}
                  </Link>
                )}
              </div>
              <p className="muted small">{user.email}</p>
            </div>
          </div>

          <form className="stack" onSubmit={onSubmit}>
            <Input
              label={t('settings.displayName')}
              placeholder={t('settings.namePlaceholder')}
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={50}
              hint={t('settings.nameHint')}
              error={update.error?.message}
            />

            <div className={s.divider} />

            <div className={s.subsection}>
              <h3 className={s.subheading}>{t('settings.notifications')}</h3>
              <label className={s.toggle}>
                <input type="checkbox" checked={notify} onChange={(e) => setNotify(e.target.checked)} />
                <span className={s.toggleText}>
                  <span>{t('settings.notifyLabel')}</span>
                  <span className="muted small">{t('settings.notifyHint', { email: user.email })}</span>
                </span>
              </label>
            </div>

            <div className={s.saveRow}>
              <span className="small muted" role="status">
                {dirty ? t('settings.unsavedChanges') : null}
              </span>
              <Button type="submit" loading={update.isPending} disabled={!dirty}>
                {t('common.saveChanges')}
              </Button>
            </div>
          </form>
        </section>

        <section className={`${s.card} ${s.prefs}`} aria-labelledby="settings-preferences">
          <h2 id="settings-preferences" className={s.sectionTitle}>
            {t('settings.preferences')}
          </h2>
          <p className="muted small">{t('settings.preferencesHint')}</p>
          <div className={s.cardRow}>
            <div className={s.prefCopy}>
              <h3 id="settings-appearance" className={s.prefTitle}>
                {t('settings.appearance')}
              </h3>
              <p className="muted small">{t('settings.appearanceHint', { site: me.siteName || 'Feedback' })}</p>
            </div>
            <div className={s.segmented} role="radiogroup" aria-label={t('settings.theme')}>
              {THEME_OPTIONS.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  role="radio"
                  aria-checked={preference === opt.value}
                  className={`${s.segment} ${preference === opt.value ? s.segmentActive : ''}`}
                  onClick={() => setPreference(opt.value)}
                >
                  {opt.icon}
                  <span>{t(opt.label)}</span>
                </button>
              ))}
            </div>
          </div>
          <div className={s.divider} />
          <div className={s.cardRow}>
            <div className={s.prefCopy}>
              <h3 id="settings-language" className={s.prefTitle}>
                {t('settings.language')}
              </h3>
              <p className="muted small">{t('settings.languageHint')}</p>
            </div>
            <LanguageSwitch />
          </div>
        </section>

        <section className={s.card} aria-labelledby="settings-sessions">
          <h2 id="settings-sessions" className={s.sectionTitle}>
            {t('settings.sessions')}
          </h2>
          <p className="muted small">{t('settings.sessionsHint')}</p>
          <Button
            type="button"
            variant="secondary"
            loading={logoutAll.isPending}
            onClick={() =>
              logoutAll.mutate(undefined, {
                onSuccess: () => navigate('/'),
                onError: (err) => toast.error(err.message),
              })
            }
          >
            {t('settings.signOutAll')}
          </Button>
        </section>

        <section className={s.activitySection} aria-labelledby="settings-activity">
          <div className={s.activityHead}>
            <div>
              <h2 id="settings-activity" className={s.sectionTitle}>
                {t('settings.activity')}
              </h2>
              <p className="muted small">{t('settings.activityHint')}</p>
            </div>
            <div className={s.segmented} role="tablist" aria-label={t('settings.activityTabs')}>
              <button
                type="button"
                role="tab"
                aria-selected={tab === 'submitted'}
                className={`${s.segment} ${tab === 'submitted' ? s.segmentActive : ''}`}
                onClick={() => setTab('submitted')}
              >
                <span>{t('settings.yourIdeas')}</span>
                {activity.data && <span className={s.count}>{submitted.length}</span>}
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={tab === 'voted'}
                className={`${s.segment} ${tab === 'voted' ? s.segmentActive : ''}`}
                onClick={() => setTab('voted')}
              >
                <span>{t('settings.voted')}</span>
                {activity.data && <span className={s.count}>{voted.length}</span>}
              </button>
            </div>
          </div>

          {activity.isPending ? (
            <div className={s.skeleton} role="status" aria-busy="true" aria-label={t('settings.loadingActivity')}>
              <div className="skel-bar" style={{ width: '100%', height: 64 }} />
              <div className="skel-bar" style={{ width: '100%', height: 64 }} />
            </div>
          ) : activity.isError ? (
            <div className={s.emptyCard}>
              <p className="error-text" role="alert">
                {activity.error.message}
              </p>
            </div>
          ) : activePosts.length === 0 ? (
            <div className={s.emptyCard}>
              <p className="muted">
                {tab === 'submitted' ? t('settings.noSubmitted') : t('settings.noVoted')}
              </p>
              <Link href={tab === 'submitted' ? '/new' : '/'} className={buttonClass('secondary')}>
                {tab === 'submitted' ? t('board.shareIdea') : t('settings.browseIdeas')}
              </Link>
            </div>
          ) : (
            <>
              <div className={s.listCard}>
                {activePosts.map((post) => (
                  <PostRow key={post.id} post={post} />
                ))}
              </div>
              {activePosts.length >= ACTIVITY_LIMIT && (
                <p className="muted small">{t('settings.showingLatest', { n: ACTIVITY_LIMIT })}</p>
              )}
            </>
          )}
        </section>
      </div>
    </div>
  )
}
