import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useState, type FormEvent, type ReactNode } from 'react'
import { Link, Redirect } from 'wouter'
import { activityQuery, meQuery, useUpdateMe } from '../api/queries'
import { Avatar } from '../components/Avatar'
import { Button, buttonClass } from '../components/Button'
import { Input } from '../components/Field'
import { ArrowLeftIcon, MonitorIcon, MoonIcon, SunIcon } from '../components/Icons'
import { PostRow } from '../components/PostRow'
import { toast } from '../components/Toast'
import { buildUrl, useDocumentTitle } from '../router'
import { useTheme, type ThemePreference } from '../theme'
import s from './settings.module.css'

type ActivityTab = 'submitted' | 'voted'

// Keep in sync with activityLimit in internal/service/posts.go.
const ACTIVITY_LIMIT = 50

const THEME_OPTIONS: Array<{ value: ThemePreference; label: string; icon: ReactNode }> = [
  { value: 'system', label: 'System', icon: <MonitorIcon size={15} /> },
  { value: 'light', label: 'Light', icon: <SunIcon size={15} /> },
  { value: 'dark', label: 'Dark', icon: <MoonIcon size={15} /> },
]

export function Settings() {
  const { data: me } = useSuspenseQuery(meQuery)
  const update = useUpdateMe()
  const { preference, setPreference } = useTheme()
  const user = me.user
  const [name, setName] = useState(user?.name ?? '')
  const [notify, setNotify] = useState(user?.notify ?? true)
  const [tab, setTab] = useState<ActivityTab>('submitted')
  const activity = useQuery({ ...activityQuery, enabled: Boolean(user) })
  useDocumentTitle('Settings')

  if (!user) {
    return <Redirect to={buildUrl('/signin', { redirect: '/settings' })} replace />
  }

  const previewName = name.trim() || user.email
  const submitted = activity.data?.submitted ?? []
  const voted = activity.data?.voted ?? []
  const activePosts = tab === 'submitted' ? submitted : voted

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    update.mutate({ name, notify }, { onSuccess: () => toast.info('Settings saved.') })
  }

  return (
    <div className={s.page}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={14} />
        All ideas
      </Link>

      <header className="page-head">
        <h1>Settings</h1>
        <p className="lead">Manage your profile, notifications, appearance, and activity.</p>
      </header>

      <div className={s.sections}>
        <section className={s.card} aria-labelledby="settings-profile">
          <div className={s.profileBar}>
            <Avatar name={previewName} size="md" isAdmin={user.isAdmin} />
            <div className={s.profileMeta}>
              <div className={s.profileNameRow}>
                <h2 id="settings-profile" className={s.profileName}>
                  {name.trim() || 'Anonymous'}
                </h2>
                {user.isAdmin && <span className={s.roleBadge}>Admin</span>}
              </div>
              <p className="muted small">{user.email}</p>
            </div>
          </div>

          <form className="stack" onSubmit={onSubmit}>
            <Input
              label="Display name"
              placeholder="e.g. Lan"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={50}
              hint="Shown next to your ideas and comments."
              error={update.error?.message}
            />

            <div className={s.divider} />

            <div className={s.subsection}>
              <h3 className={s.subheading}>Notifications</h3>
              <label className={s.check}>
                <input type="checkbox" checked={notify} onChange={(e) => setNotify(e.target.checked)} />
                <span>
                  <span>Email me when an idea I follow changes status</span>
                  <span className="muted small">
                    Sent to {user.email}. Turn it off here or from the link in any of those emails.
                  </span>
                </span>
              </label>
            </div>

            <div className="actions-end">
              <Button type="submit" loading={update.isPending}>
                Save changes
              </Button>
            </div>
          </form>
        </section>

        <section className={s.card} aria-labelledby="settings-appearance">
          <div className={s.cardRow}>
            <div>
              <h2 id="settings-appearance" className={s.sectionTitle}>
                Appearance
              </h2>
              <p className="muted small">Choose how {me.siteName || 'Feedback'} looks on this device.</p>
            </div>
            <div className={s.segmented} role="radiogroup" aria-label="Theme">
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
                  <span>{opt.label}</span>
                </button>
              ))}
            </div>
          </div>
        </section>

        <section className={s.activitySection} aria-labelledby="settings-activity">
          <div className={s.activityHead}>
            <div>
              <h2 id="settings-activity" className={s.sectionTitle}>
                Your activity
              </h2>
              <p className="muted small">Ideas you shared and ideas you follow by voting.</p>
            </div>
            <div className={s.segmented} role="tablist" aria-label="Activity lists">
              <button
                type="button"
                role="tab"
                aria-selected={tab === 'submitted'}
                className={`${s.segment} ${tab === 'submitted' ? s.segmentActive : ''}`}
                onClick={() => setTab('submitted')}
              >
                <span>Your ideas</span>
                {activity.data && <span className={s.count}>{submitted.length}</span>}
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={tab === 'voted'}
                className={`${s.segment} ${tab === 'voted' ? s.segmentActive : ''}`}
                onClick={() => setTab('voted')}
              >
                <span>Voted</span>
                {activity.data && <span className={s.count}>{voted.length}</span>}
              </button>
            </div>
          </div>

          {activity.isPending ? (
            <div className={s.skeleton} aria-busy="true" aria-label="Loading activity">
              <div className="skel-bar" style={{ width: '100%', height: 64 }} />
              <div className="skel-bar" style={{ width: '100%', height: 64 }} />
            </div>
          ) : activity.isError ? (
            <div className={s.emptyCard}>
              <p className="error-text">{activity.error.message}</p>
            </div>
          ) : activePosts.length === 0 ? (
            <div className={s.emptyCard}>
              <p className="muted">
                {tab === 'submitted'
                  ? "You haven't shared any ideas yet."
                  : "You haven't voted on any ideas yet."}
              </p>
              <Link href={tab === 'submitted' ? '/new' : '/'} className={buttonClass('secondary')}>
                {tab === 'submitted' ? 'Share an idea' : 'Browse ideas'}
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
                <p className="muted small">Showing the latest {ACTIVITY_LIMIT} only.</p>
              )}
            </>
          )}
        </section>
      </div>
    </div>
  )
}
