import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, Redirect } from 'wouter'
import {
  adminSettingsQuery,
  adminUsersQuery,
  apiTokensQuery,
  deliveriesQuery,
  meQuery,
  useCreateApiToken,
  useCreateCategory,
  useCreateStatus,
  useDeleteCategory,
  useDeleteStatus,
  usePreviewImport,
  useRunImport,
  useRetryMail,
  useRevokeApiToken,
  useRenameStatus,
  useSetUserRole,
  useTestWebhook,
  useSendDigestPreview,
  useSetLogo,
  useUpdateAdminSettings,
  useUpdateCategory,
} from '../api/queries'
import { ApiError } from '../api/client'
import { STATUS_KINDS, type AdminSettings, type AdminUser, type Category, type ImportReport, type StatusDef, type StatusKind } from '../api/types'
import { AdminTabs } from '../components/AdminTabs'
import { Avatar } from '../components/Avatar'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { fieldClass, Input } from '../components/Field'
import { ArrowLeftIcon, CheckIcon, PencilIcon } from '../components/Icons'
import { timeAgo } from '../components/text'
import { toast } from '../components/Toast'
import { statusText, useT, type MessageKey } from '../i18n'
import { useDocumentTitle } from '../router'
import { accentTokens } from '../brand'
import { useUnsavedChanges } from '../useUnsavedChanges'
import s from './admin.module.css'

const NAV: Array<{ id: string; label: MessageKey }> = [
  { id: 'workspace', label: 'adminConsole.navWorkspace' },
  { id: 'notifications', label: 'adminConsole.navNotifications' },
  { id: 'access', label: 'adminConsole.navAccess' },
  { id: 'topics', label: 'adminConsole.navTopics' },
  { id: 'statuses', label: 'adminConsole.navStatuses' },
  { id: 'import', label: 'adminConsole.navImport' },
  { id: 'export', label: 'adminConsole.navExport' },
  { id: 'deliveries', label: 'adminConsole.navDeliveries' },
  { id: 'api', label: 'adminConsole.navApi' },
  { id: 'team', label: 'adminConsole.navTeam' },
]

export function AdminPage() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  useDocumentTitle(t('adminConsole.pageTitle'))

  if (!me.user) {
    return <Redirect to="/signin?redirect=/admin/settings" replace />
  }
  if (!me.user.isAdmin) {
    return (
      <>
        <h1 className="visually-hidden">{t('adminConsole.pageTitle')}</h1>
        <EmptyState
          title={t('error.forbidden')}
          body={t('adminConsole.forbiddenBody')}
          action={
            <Link href="/" className="back">
              <ArrowLeftIcon size={14} />
              <span>{t('common.allIdeas')}</span>
            </Link>
          }
        />
      </>
    )
  }

  return (
    <AdminContent
      categories={me.site?.categories ?? []}
      statuses={me.site?.statuses ?? []}
      currentUserId={me.user.id}
    />
  )
}

function AdminContent({
  categories,
  statuses,
  currentUserId,
}: {
  categories: Category[]
  statuses: StatusDef[]
  currentUserId: number
}) {
  const t = useT()
  const { data: settings } = useSuspenseQuery(adminSettingsQuery)
  const { data: users } = useSuspenseQuery(adminUsersQuery)
  const mobileNav = useRef<HTMLDetailsElement>(null)
  const [active, setActive] = useState(() => {
    const hash = window.location.hash.slice(1)
    return NAV.some((item) => item.id === hash) ? hash : 'workspace'
  })

  useEffect(() => {
    const ids = NAV.map((item) => item.id)
    function update() {
      if (window.scrollY > 0 && window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 4) {
        setActive(ids[ids.length - 1] ?? 'workspace')
        return
      }
      let current = ids[0] ?? 'workspace'
      for (const id of ids) {
        const el = document.getElementById(id)
        if (el && el.getBoundingClientRect().top <= 140) current = id
      }
      setActive(current)
    }
    update()
    window.addEventListener('scroll', update, { passive: true })
    window.addEventListener('resize', update)
    return () => {
      window.removeEventListener('scroll', update)
      window.removeEventListener('resize', update)
    }
  }, [])

  function jump(id: string) {
    if (mobileNav.current) mobileNav.current.open = false
    const target = document.getElementById(id)
    target?.scrollIntoView({ block: 'start' })
    target?.focus({ preventScroll: true })
    window.history.replaceState(null, '', `#${id}`)
    setActive(id)
  }

  return (
    <div className={`${s.page} wide`}>
      <AdminTabs />

      <header className="page-head">
        <h1>{t('adminConsole.pageTitle')}</h1>
        <p className="lead">{t('adminConsole.lead')}</p>
      </header>

      <div className={s.layout}>
        <aside className={s.rail}>
          <nav className={s.nav} aria-label={t('adminConsole.onThisPage')}>
            <p className={s.navTitle}>{t('adminConsole.onThisPage')}</p>
            <SectionLinks active={active} onJump={jump} />
          </nav>
          <details className={s.mobileNav} ref={mobileNav}>
            <summary className={s.mobileSummary}>{t('adminConsole.onThisPage')}</summary>
            <nav className={s.mobileLinks} aria-label={t('adminConsole.onThisPage')}>
              <SectionLinks active={active} onJump={jump} />
            </nav>
          </details>
        </aside>

        <div className={s.content}>
          <SettingsForm initial={settings} />
          <CategoriesCard categories={categories} />
          <StatusesCard statuses={statuses} />
          <ImportCard statuses={statuses} />
          <ExportCard />
          <DeliveriesCard />
          <ApiTokensCard />
          <TeamCard users={users} settings={settings} currentUserId={currentUserId} />
        </div>
      </div>
    </div>
  )
}

function SectionLinks({ active, onJump }: { active: string; onJump: (id: string) => void }) {
  const t = useT()
  return (
    <>
      {NAV.map((item) => (
        <a
          key={item.id}
          href={`#${item.id}`}
          className={`${s.navLink} ${active === item.id ? s.navLinkActive : ''}`}
          aria-current={active === item.id ? 'location' : undefined}
          onClick={(event) => {
            event.preventDefault()
            onJump(item.id)
          }}
        >
          {t(item.label)}
        </a>
      ))}
    </>
  )
}

type Section = 'workspace' | 'notifications' | 'access'

const SECTION_TITLES: Record<Section, MessageKey> = {
  workspace: 'adminConsole.branding',
  notifications: 'adminConsole.notifications',
  access: 'adminConsole.access',
}

function SettingsForm({ initial }: { initial: AdminSettings }) {
  const t = useT()
  const [baseline, setBaseline] = useState(initial)
  const [siteName, setSiteName] = useState(initial.siteName)
  const [heroTitle, setHeroTitle] = useState(initial.heroTitle)
  const [heroLead, setHeroLead] = useState(initial.heroLead)
  const [webhookUrl, setWebhookUrl] = useState(initial.webhookUrl)
  const [webhookSecret, setWebhookSecret] = useState('')
  const [clearSecret, setClearSecret] = useState(false)
  const [notifyAdmins, setNotifyAdmins] = useState(initial.notifyAdminsNewPost)
  const [weeklyDigest, setWeeklyDigest] = useState(initial.weeklyDigest)
  const [privateBoard, setPrivateBoard] = useState(initial.privateBoard)
  const [allowedDomains, setAllowedDomains] = useState(initial.allowedDomains)
  const [embedOrigins, setEmbedOrigins] = useState(initial.embedOrigins)
  const [conflict, setConflict] = useState(false)

  useEffect(() => {
    // A 409 refetch carries a new version. Adopt it so the edits we kept can be saved.
    if (conflict) setBaseline((b) => ({ ...b, version: initial.version }))
  }, [conflict, initial.version])

  const save = useUpdateAdminSettings()
  const testWh = useTestWebhook()
  const digestPreview = useSendDigestPreview()

  const [accent, setAccent] = useState(initial.accentColor)

  const webhookDirty =
    webhookUrl !== baseline.webhookUrl || webhookSecret.trim() !== '' || clearSecret
  const sectionDirty: Record<Section, boolean> = {
    workspace:
      siteName !== baseline.siteName ||
      heroTitle !== baseline.heroTitle ||
      heroLead !== baseline.heroLead ||
      accent !== baseline.accentColor,
    notifications:
      webhookDirty ||
      notifyAdmins !== baseline.notifyAdminsNewPost ||
      weeklyDigest !== baseline.weeklyDigest,
    access:
      privateBoard !== baseline.privateBoard ||
      allowedDomains !== baseline.allowedDomains ||
      embedOrigins !== baseline.embedOrigins,
  }
  const dirty = sectionDirty.workspace || sectionDirty.notifications || sectionDirty.access
  const [savingSection, setSavingSection] = useState<Section | null>(null)
  const [errorSection, setErrorSection] = useState<Section | null>(null)

  useUnsavedChanges(dirty, t('common.unsavedLeave'))

  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const snippet = `<script src="${origin}/widget.js" defer></script>`
  const directNew = `${origin}/new`

  /** Saves one card's fields only; edits in the other cards stay as they are. */
  function saveSection(section: Section) {
    if (save.isPending) return
    const fields =
      section === 'workspace'
        ? { siteName, heroTitle, heroLead, accentColor: accent }
        : section === 'notifications'
          ? {
              webhookUrl,
              ...(webhookSecret.trim()
                ? { webhookSecret: webhookSecret.trim() }
                : clearSecret
                  ? { webhookSecret: '' }
                  : {}),
              notifyAdminsNewPost: notifyAdmins,
              weeklyDigest,
            }
          : { privateBoard, allowedDomains, embedOrigins }
    setSavingSection(section)
    setErrorSection(null)
    save.mutate(
      { ...fields, version: baseline.version },
      {
        onSuccess: (next) => {
          setBaseline(next)
          if (section === 'workspace') {
            setSiteName(next.siteName)
            setHeroTitle(next.heroTitle)
            setHeroLead(next.heroLead)
            setAccent(next.accentColor)
          } else if (section === 'notifications') {
            setWebhookUrl(next.webhookUrl)
            setNotifyAdmins(next.notifyAdminsNewPost)
            setWeeklyDigest(next.weeklyDigest)
            setWebhookSecret('')
            setClearSecret(false)
          } else {
            setPrivateBoard(next.privateBoard)
            setAllowedDomains(next.allowedDomains)
            setEmbedOrigins(next.embedOrigins)
          }
          setConflict(false)
          toast.info(t('adminConsole.sectionSaved'))
        },
        onError: (err) => {
          if (err instanceof ApiError && err.status === 409) setConflict(true)
          setErrorSection(section)
          toast.error(err.message)
        },
        onSettled: () => setSavingSection(null),
      },
    )
  }

  function sectionFooter(section: Section, disabled = false) {
    const isDirty = sectionDirty[section]
    const showError = errorSection === section && save.error
    return (
      <div className={`${s.sectionFooter} ${isDirty ? s.sectionFooterDirty : ''}`}>
        <span className="small muted" role={showError ? 'alert' : 'status'}>
          {showError ? (
            <span className="error-text">
              {save.error?.message}
              {conflict && <> {t('adminConsole.settingsConflict')}</>}
            </span>
          ) : isDirty ? (
            t('adminConsole.sectionUnsaved')
          ) : null}
        </span>
        <Button
          type="submit"
          size="sm"
          loading={savingSection === section}
          disabled={!isDirty || disabled}
          aria-label={t('adminConsole.saveSection', { section: t(SECTION_TITLES[section]) })}
        >
          {t('common.saveChanges')}
        </Button>
      </div>
    )
  }

  const submit = (section: Section) => (e: FormEvent) => {
    e.preventDefault()
    saveSection(section)
  }

  return (
    <div className={s.group}>
      <div className={s.formGroup}>
        <section id="workspace" className={s.card} tabIndex={-1} aria-labelledby="workspace-title">
          <form className={s.sectionForm} onSubmit={submit('workspace')}>
          <h2 id="workspace-title" className={s.sectionTitle}>{t('adminConsole.branding')}</h2>
          <Input
            label={t('adminConsole.siteName')}
            value={siteName}
            onChange={(e) => setSiteName(e.target.value)}
            maxLength={60}
            required
          />
          <Input
            label={t('adminConsole.heroTitle')}
            placeholder={t('board.heroTitle')}
            value={heroTitle}
            onChange={(e) => setHeroTitle(e.target.value)}
            maxLength={120}
          />
          <Input
            label={t('adminConsole.heroLead')}
            placeholder={t('board.heroLead')}
            value={heroLead}
            onChange={(e) => setHeroLead(e.target.value)}
            maxLength={240}
          />
          <div className={s.preview} aria-hidden="true">
            <span className={s.previewLabel}>{t('adminConsole.preview')}</span>
            <p className={s.previewTitle}>{heroTitle.trim() || t('board.heroTitle')}</p>
            <p className={s.previewLead}>{heroLead.trim() || t('board.heroLead')}</p>
          </div>
          <AccentField value={accent} onChange={setAccent} />
          {sectionFooter('workspace', !siteName.trim())}
          </form>
          <LogoField logoUrl={baseline.logoUrl} onChange={(next: AdminSettings) => setBaseline((b) => ({ ...b, logoUrl: next.logoUrl }))} />
        </section>

        <section id="notifications" className={s.card} tabIndex={-1} aria-labelledby="notifications-title">
          <form className={s.sectionForm} onSubmit={submit('notifications')}>
          <h2 id="notifications-title" className={s.sectionTitle}>{t('adminConsole.notifications')}</h2>
          {baseline.mailFailed > 0 && (
            <p className="error-text small" role="alert">
              {t('adminConsole.mailFailed', { n: baseline.mailFailed })}
            </p>
          )}
          <label className={s.toggle}>
            <input
              type="checkbox"
              checked={notifyAdmins}
              onChange={(e) => setNotifyAdmins(e.target.checked)}
            />
            <span className={s.toggleText}>
              <span>{t('adminConsole.notifyAdmins')}</span>
              <span className="muted small">{t('adminConsole.notifyAdminsHint')}</span>
            </span>
          </label>
          <label className={s.toggle}>
            <input
              type="checkbox"
              checked={weeklyDigest}
              onChange={(e) => setWeeklyDigest(e.target.checked)}
            />
            <span className={s.toggleText}>
              <span>{t('adminConsole.weeklyDigest')}</span>
              <span className="muted small">{t('adminConsole.weeklyDigestHint')}</span>
            </span>
          </label>
          <div className={s.actions}>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              loading={digestPreview.isPending}
              onClick={() =>
                digestPreview.mutate(undefined, {
                  onSuccess: () => toast.info(t('adminConsole.digestPreviewSent')),
                  onError: (err) => toast.error(err.message),
                })
              }
            >
              {t('adminConsole.digestPreview')}
            </Button>
          </div>
          <Input
            label={t('adminConsole.webhookUrl')}
            placeholder="https://hooks.slack.com/services/..."
            value={webhookUrl}
            onChange={(e) => setWebhookUrl(e.target.value)}
            hint={t('adminConsole.webhookHint')}
          />
          <Input
            label={t('adminConsole.webhookSecret')}
            type="password"
            placeholder={baseline.webhookSecretSet ? '••••••••' : ''}
            value={webhookSecret}
            onChange={(e) => {
              setWebhookSecret(e.target.value)
              if (e.target.value) setClearSecret(false)
            }}
            hint={t('adminConsole.webhookSecretHint')}
            disabled={clearSecret}
          />
          {baseline.webhookSecretSet && (
            <label className={s.toggle}>
              <input
                type="checkbox"
                checked={clearSecret}
                onChange={(e) => {
                  setClearSecret(e.target.checked)
                  if (e.target.checked) setWebhookSecret('')
                }}
              />
              <span className={s.toggleText}>
                <span>{t('adminConsole.webhookClear')}</span>
              </span>
            </label>
          )}
          <div className={s.actions}>
            {webhookDirty && <span className="muted small">{t('adminConsole.webhookSaveFirst')}</span>}
            <Button
              type="button"
              variant="secondary"
              size="sm"
              loading={testWh.isPending}
              disabled={!webhookUrl.trim() || webhookDirty}
              onClick={() =>
                testWh.mutate(undefined, {
                  onSuccess: () => toast.info(t('adminConsole.webhookTestOk')),
                  onError: (err) => toast.error(err.message),
                })
              }
            >
              {t('adminConsole.webhookTest')}
            </Button>
          </div>
          {sectionFooter('notifications')}
          </form>
        </section>

        <section id="access" className={s.card} tabIndex={-1} aria-labelledby="access-title">
          <form className={s.sectionForm} onSubmit={submit('access')}>
          <h2 id="access-title" className={s.sectionTitle}>{t('adminConsole.access')}</h2>
          <label className={s.toggle}>
            <input
              type="checkbox"
              checked={privateBoard}
              onChange={(e) => setPrivateBoard(e.target.checked)}
            />
            <span className={s.toggleText}>
              <span>{t('adminConsole.privateBoard')}</span>
              <span className="muted small">{t('adminConsole.privateBoardHint')}</span>
            </span>
          </label>
          <Input
            label={t('adminConsole.allowedDomains')}
            placeholder="company.com, acme.vn"
            value={allowedDomains}
            onChange={(e) => setAllowedDomains(e.target.value)}
            hint={t('adminConsole.allowedDomainsHint')}
          />
          <Input
            label={t('adminConsole.embedOrigins')}
            placeholder="https://app.example.com"
            value={embedOrigins}
            onChange={(e) => setEmbedOrigins(e.target.value)}
            hint={t('adminConsole.embedOriginsHint')}
          />
          <div className={s.subsection}>
            <h3 className={s.subsectionTitle}>{t('adminConsole.embed')}</h3>
            <p className="muted small">{t('adminConsole.embedHint')}</p>
            <CopySnippet value={snippet} />
            <p className="muted small">{t('adminConsole.directLinkHint')}</p>
            <CopySnippet value={directNew} />
          </div>
          {sectionFooter('access')}
          </form>
        </section>

      </div>
    </div>
  )
}

const ACCENT_PRESETS = ['#4f46e5', '#0ea5e9', '#0f766e', '#16a34a', '#ea580c', '#e11d48', '#9333ea', '#111827']

/** Accent colour picker: presets, a native picker, and the hex value. Empty means the default indigo. */
function AccentField({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const t = useT()
  const current = value || '#4f46e5'
  const tokens = accentTokens(current, 'light')
  return (
    <fieldset className={s.accentField}>
      <legend className={s.fieldLegend}>{t('adminConsole.accent')}</legend>
      <div className={s.swatches}>
        {ACCENT_PRESETS.map((hex) => (
          <button
            key={hex}
            type="button"
            className={`${s.swatch} ${current === hex ? s.swatchActive : ''}`}
            style={{ background: hex }}
            aria-label={hex}
            aria-pressed={current === hex}
            onClick={() => onChange(hex === '#4f46e5' ? '' : hex)}
          />
        ))}
        <label className={s.customColor}>
          <input
            type="color"
            value={current}
            onChange={(e) => onChange(e.target.value.toLowerCase())}
            aria-label={t('adminConsole.accentCustom')}
          />
          <code>{current}</code>
        </label>
      </div>
      <p className="muted small">{t('adminConsole.accentHint')}</p>
      {tokens && (
        <div className={s.accentPreview} aria-hidden="true">
          <span className={s.accentButton} style={{ background: tokens.accent, color: tokens.contrast }}>
            {t('adminConsole.accentSample')}
          </span>
          <span style={{ color: tokens.accent }}>{t('adminConsole.accentLink')}</span>
        </div>
      )}
    </fieldset>
  )
}

/** Logo upload. Saved straight away, separate from the card's other fields. */
function LogoField({ logoUrl, onChange }: { logoUrl: string; onChange: (next: AdminSettings) => void }) {
  const t = useT()
  const setLogo = useSetLogo()
  const inputRef = useRef<HTMLInputElement>(null)

  function send(file: File | null) {
    setLogo.mutate(file, {
      onSuccess: (next) => {
        onChange(next)
        toast.info(file ? t('adminConsole.logoSaved') : t('adminConsole.logoRemoved'))
      },
      onError: (err) => toast.error(err.message),
    })
  }

  return (
    <div className={s.logoField}>
      <h3 className={s.subsectionTitle}>{t('adminConsole.logo')}</h3>
      <div className={s.logoRow}>
        <div className={s.logoBox}>
          {logoUrl ? <img src={logoUrl} alt={t('adminConsole.logoCurrent')} /> : <span className="muted small">{t('adminConsole.logoNone')}</span>}
        </div>
        <div className={s.actions}>
          <input
            ref={inputRef}
            type="file"
            accept="image/png,image/jpeg,image/gif"
            hidden
            onChange={(e) => {
              const file = e.target.files?.[0]
              e.target.value = ''
              if (file) send(file)
            }}
          />
          {logoUrl && (
            <Button type="button" variant="ghost" size="sm" disabled={setLogo.isPending} onClick={() => send(null)}>
              {t('adminConsole.logoRemove')}
            </Button>
          )}
          <Button type="button" variant="secondary" size="sm" loading={setLogo.isPending} onClick={() => inputRef.current?.click()}>
            {logoUrl ? t('adminConsole.logoReplace') : t('adminConsole.logoUpload')}
          </Button>
        </div>
      </div>
      <p className="muted small">{t('adminConsole.logoHint')}</p>
    </div>
  )
}

function CategoriesCard({ categories }: { categories: Category[] }) {
  const t = useT()
  const [newName, setNewName] = useState('')
  const create = useCreateCategory()
  const update = useUpdateCategory()
  const del = useDeleteCategory()

  function onAdd(e: FormEvent) {
    e.preventDefault()
    if (!newName.trim() || create.isPending) return
    create.mutate(newName, {
      onSuccess: () => {
        setNewName('')
        toast.info(t('adminConsole.categoryAdded'))
      },
      onError: (err) => toast.error(err.message),
    })
  }

  return (
    <section id="topics" className={s.card} tabIndex={-1} aria-labelledby="topics-title">
      <h2 id="topics-title" className={s.sectionTitle}>{t('adminConsole.categories')}</h2>
      <div className={s.catList}>
        {categories.map((cat) => (
          <CategoryRow
            key={`${cat.id}:${cat.name}`}
            cat={cat}
            onSave={(name) =>
              update.mutate(
                { id: cat.id, name, position: cat.position },
                { onSuccess: () => toast.info(t('post.saved')), onError: (e) => toast.error(e.message) },
              )
            }
            onDelete={() =>
              del.mutate(cat.id, {
                onSuccess: () => toast.info(t('adminConsole.categoryDeleted')),
                onError: (e) => toast.error(e.message),
              })
            }
          />
        ))}
      </div>
      <form className={s.inlineForm} onSubmit={onAdd}>
        <div className={s.inlineGrow}>
          <Input
            label={t('adminConsole.newCategory')}
            placeholder={t('adminConsole.newCategoryPlaceholder')}
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            maxLength={40}
          />
        </div>
        <Button type="submit" loading={create.isPending} disabled={!newName.trim()}>
          {t('adminConsole.addCategory')}
        </Button>
      </form>
    </section>
  )
}

function CategoryRow({
  cat,
  onSave,
  onDelete,
}: {
  cat: Category
  onSave: (name: string) => void
  onDelete: () => void
}) {
  const t = useT()
  const [name, setName] = useState(cat.name)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const dirty = name.trim() !== '' && name.trim() !== cat.name
  return (
    <div className={s.catItem}>
      <div className={s.catRow}>
        <span className={s.editHint} aria-hidden="true">
          <PencilIcon size={12} />
        </span>
        <input
          className={s.nameInput}
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={40}
          aria-label={cat.name}
        />
        <span className={s.slug}>{cat.slug}</span>
        {dirty && (
          <Button type="button" variant="secondary" size="sm" onClick={() => onSave(name)}>
            {t('common.save')}
          </Button>
        )}
        {!confirmDelete && (
          <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmDelete(true)}>
            {t('common.delete')}
          </Button>
        )}
      </div>
      {confirmDelete && (
        <div className={s.confirm} role="group" aria-label={t('comment.confirmGroup')}>
          <span className={s.confirmText}>{t('adminConsole.categoryDeleteConfirm', { name: cat.name })}</span>
          <Button
            type="button"
            variant="danger"
            size="sm"
            onClick={() => {
              setConfirmDelete(false)
              onDelete()
            }}
          >
            {t('comment.yesDelete')}
          </Button>
          <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setConfirmDelete(false)}>
            {t('comment.cancel')}
          </Button>
        </div>
      )}
    </div>
  )
}


function StatusesCard({ statuses }: { statuses: StatusDef[] }) {
  const t = useT()
  const [newName, setNewName] = useState('')
  const [newKind, setNewKind] = useState<StatusKind>('open')
  const create = useCreateStatus()
  const rename = useRenameStatus()
  const del = useDeleteStatus()
  const hasSingletonStage = STATUS_KINDS.some((kind) => statuses.filter((status) => status.kind === kind).length === 1)

  function onAdd(e: FormEvent) {
    e.preventDefault()
    if (!newName.trim() || create.isPending) return
    create.mutate(
      { name: newName, kind: newKind },
      {
        onSuccess: () => {
          setNewName('')
          toast.info(t('adminConsole.statusAdded'))
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  return (
    <section id="statuses" className={s.card} tabIndex={-1} aria-labelledby="statuses-title">
      <h2 id="statuses-title" className={s.sectionTitle}>{t('adminConsole.statuses')}</h2>
      <p className="muted small">{t('adminConsole.statusesHint')}</p>
      <div className={s.stageList}>
        {STATUS_KINDS.map((kind) => {
          const group = statuses.filter((status) => status.kind === kind)
          if (group.length === 0) return null
          return (
            <div key={kind} className={s.stage}>
              <h3 className={s.stageTitle}>{t(`status.${kind}`)}</h3>
              <div className={s.catList}>
                {group.map((status) => (
                  <StatusRow
                    key={`${status.slug}:${status.name}`}
                    status={status}
                    statuses={statuses}
                    onRename={(name) =>
                      rename.mutate(
                        { slug: status.slug, name },
                        { onSuccess: () => toast.info(t('adminConsole.statusSaved')), onError: (e) => toast.error(e.message) },
                      )
                    }
                    onDelete={(moveTo) =>
                      del.mutate(
                        { slug: status.slug, moveTo },
                        { onSuccess: () => toast.info(t('adminConsole.statusDeleted')), onError: (e) => toast.error(e.message) },
                      )
                    }
                  />
                ))}
              </div>
            </div>
          )
        })}
      </div>
      {hasSingletonStage && <p className="muted small">{t('adminConsole.statusesKeepOne')}</p>}
      <form className={s.inlineForm} onSubmit={onAdd}>
        <div className={s.inlineGrow}>
          <Input
            label={t('adminConsole.newStatus')}
            placeholder={t('adminConsole.newStatusPlaceholder')}
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            maxLength={40}
          />
        </div>
        <div>
          <label className={s.selectLabel} htmlFor="new-status-kind">
            {t('adminConsole.statusStage')}
          </label>
          <select
            id="new-status-kind"
            className={fieldClass}
            value={newKind}
            onChange={(e) => setNewKind(e.target.value as StatusKind)}
          >
            {STATUS_KINDS.map((kind) => (
              <option key={kind} value={kind}>
                {t(`status.${kind}`)}
              </option>
            ))}
          </select>
        </div>
        <Button type="submit" loading={create.isPending} disabled={!newName.trim()}>
          {t('adminConsole.addStatus')}
        </Button>
      </form>
    </section>
  )
}

function StatusRow({
  status,
  statuses,
  onRename,
  onDelete,
}: {
  status: StatusDef
  statuses: StatusDef[]
  onRename: (name: string) => void
  onDelete: (moveTo: string) => void
}) {
  const t = useT()
  const defaultName = t(`status.${status.kind}`)
  const shown = status.name || defaultName
  const [name, setName] = useState(shown)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const alternatives = statuses.filter((s) => s.kind === status.kind && s.slug !== status.slug)
  const [moveTo, setMoveTo] = useState(alternatives[0]?.slug ?? '')
  const target = alternatives.some((alt) => alt.slug === moveTo) ? moveTo : alternatives[0]?.slug ?? ''
  const dirty = name.trim() !== '' && name.trim() !== shown

  return (
    <div className={s.catItem}>
      <div className={s.catRow}>
        <span className={s.editHint} aria-hidden="true">
          <PencilIcon size={12} />
        </span>
        <input
          className={s.nameInput}
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={40}
          aria-label={shown}
        />
        <span className={s.slug}>{status.slug}</span>
        <span className={s.statusCount}>{t('adminConsole.statusIdeas', { n: status.postCount })}</span>
        {dirty && (
          <Button type="button" variant="secondary" size="sm" onClick={() => onRename(name.trim())}>
            {t('common.save')}
          </Button>
        )}
        {!confirmDelete && alternatives.length > 0 && (
          <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmDelete(true)}>
            {t('common.delete')}
          </Button>
        )}
      </div>
      {confirmDelete && (
        <div className={s.confirm} role="group" aria-label={t('comment.confirmGroup')}>
          <span className={s.confirmText}>
            {t('adminConsole.statusDeleteConfirm', { name: shown, n: status.postCount })}
          </span>
          <select
            className={fieldClass}
            aria-label={t('adminConsole.statusMoveTo')}
            value={target}
            onChange={(e) => setMoveTo(e.target.value)}
          >
            {alternatives.map((alt) => (
              <option key={alt.slug} value={alt.slug}>
                {alt.name || t(`status.${alt.kind}`)}
              </option>
            ))}
          </select>
          <Button
            type="button"
            variant="danger"
            size="sm"
            disabled={!target}
            onClick={() => {
              setConfirmDelete(false)
              onDelete(target)
            }}
          >
            {t('comment.yesDelete')}
          </Button>
          <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setConfirmDelete(false)}>
            {t('comment.cancel')}
          </Button>
        </div>
      )}
    </div>
  )
}

const IDEAS_TEMPLATE =
  [
    'title,body,status,category,votes,author_email,author_name,response,created_at',
    '"Dark mode","Easier on the eyes at night.","planned","Design",12,"customer@example.com","Lan","We are on it.","2025-01-02"',
  ].join('\n') + '\n'

const COMMENTS_TEMPLATE =
  [
    'post_title,body,author_email,author_name,created_at',
    '"Dark mode","Please ship this.","teammate@example.com","Minh","2025-01-03"',
  ].join('\n') + '\n'

function downloadFile(name: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  document.body.appendChild(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 0)
}

/** Data out: the same columns as the import, so a file moves between instances. */
function ExportCard() {
  const t = useT()
  return (
    <section id="export" className={s.card} tabIndex={-1} aria-labelledby="export-title">
      <h2 id="export-title" className={s.sectionTitle}>{t('adminConsole.export')}</h2>
      <p className="muted small">{t('adminConsole.exportHint')}</p>
      <div className={s.templateLinks}>
        <a className={buttonClass('secondary', false, 'sm')} href="/api/admin/export?kind=ideas" download>
          {t('adminConsole.exportIdeas')}
        </a>
        <a className={buttonClass('secondary', false, 'sm')} href="/api/admin/export?kind=comments" download>
          {t('adminConsole.exportComments')}
        </a>
      </div>
    </section>
  )
}

function DeliveriesCard() {
  const t = useT()
  const { data, isPending, isError, refetch, isFetching } = useQuery(deliveriesQuery)
  const retry = useRetryMail()

  return (
    <section id="deliveries" className={s.card} tabIndex={-1} aria-labelledby="deliveries-title">
      <div className={s.cardHead}>
        <h2 id="deliveries-title" className={s.sectionTitle}>{t('adminConsole.deliveries')}</h2>
        <Button type="button" variant="ghost" size="sm" loading={isFetching} onClick={() => void refetch()}>
          {t('adminConsole.deliveriesRefresh')}
        </Button>
      </div>
      <p className="muted small">{t('adminConsole.deliveriesHint')}</p>
      {isPending ? (
        <p className="muted small">{t('common.loading')}</p>
      ) : isError ? (
        <p className="error-text small">{t('error.unknown')}</p>
      ) : (
        <>
          <h3 className={s.subsectionTitle}>{t('adminConsole.mailQueue', { n: data.mailQueue.length })}</h3>
          {data.mailQueue.length === 0 ? (
            <p className="muted small">{t('adminConsole.mailQueueEmpty')}</p>
          ) : (
            <>
              <ul className={s.deliveryList}>
                {data.mailQueue.map((m) => (
                  <li key={m.id} className={s.deliveryRow}>
                    <span className={m.attempts > 0 ? s.dotFail : s.dotWait} aria-hidden />
                    <span className={s.deliveryMain}>
                      <span className={s.deliverySubject}>{m.subject}</span>
                      <span className="muted small">
                        {m.to} ·{' '}
                        {m.attempts > 0
                          ? t('adminConsole.mailRetrying', { n: m.attempts, when: timeAgo(m.createdAt) })
                          : t('adminConsole.mailWaiting')}
                      </span>
                      {m.lastError && <span className={s.deliveryError}>{m.lastError}</span>}
                    </span>
                  </li>
                ))}
              </ul>
              <div className={s.actions}>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  loading={retry.isPending}
                  onClick={() =>
                    retry.mutate(undefined, {
                      onSuccess: () => toast.info(t('adminConsole.mailRetryQueued')),
                      onError: (err) => toast.error(err.message),
                    })
                  }
                >
                  {t('adminConsole.mailRetryNow')}
                </Button>
              </div>
            </>
          )}

          <h3 className={s.subsectionTitle}>{t('adminConsole.mailRecent')}</h3>
          {data.mailRecent.length === 0 ? (
            <p className="muted small">{t('adminConsole.deliveriesNone')}</p>
          ) : (
            <ul className={s.deliveryList}>
              {data.mailRecent.slice(0, 15).map((m, i) => (
                <li key={i} className={s.deliveryRow}>
                  <span className={m.ok ? s.dotOk : s.dotFail} aria-hidden />
                  <span className={s.deliveryMain}>
                    <span className={s.deliverySubject}>{m.subject}</span>
                    <span className="muted small">
                      {m.to} · {m.ok ? t('adminConsole.deliveredOk') : t('adminConsole.deliveredFail')} ·{' '}
                      {timeAgo(m.at)}
                    </span>
                    {m.error && <span className={s.deliveryError}>{m.error}</span>}
                  </span>
                </li>
              ))}
            </ul>
          )}

          <h3 className={s.subsectionTitle}>{t('adminConsole.webhookRecent')}</h3>
          {data.webhooks.length === 0 ? (
            <p className="muted small">{t('adminConsole.deliveriesNone')}</p>
          ) : (
            <ul className={s.deliveryList}>
              {data.webhooks.slice(0, 15).map((w, i) => (
                <li key={i} className={s.deliveryRow}>
                  <span className={w.ok ? s.dotOk : s.dotFail} aria-hidden />
                  <span className={s.deliveryMain}>
                    <span className={s.deliverySubject}>
                      <code>{w.event}</code> → {w.host}
                    </span>
                    <span className="muted small">
                      {w.ok ? t('adminConsole.deliveredOk') : t('adminConsole.deliveredFail')} ·{' '}
                      {timeAgo(w.at)}
                      {w.attempts > 1 && <> · {t('adminConsole.attempts', { n: w.attempts })}</>}
                    </span>
                    {w.error && <span className={s.deliveryError}>{w.error}</span>}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </section>
  )
}

function ApiTokensCard() {
  const t = useT()
  const { data, isPending, isError } = useQuery(apiTokensQuery)
  const create = useCreateApiToken()
  const revoke = useRevokeApiToken()
  const [name, setName] = useState('')
  const [scope, setScope] = useState<'read' | 'write'>('read')
  const [fresh, setFresh] = useState<{ name: string; token: string } | null>(null)
  const [confirmId, setConfirmId] = useState<number | null>(null)
  const origin = typeof window !== 'undefined' ? window.location.origin : ''

  function onCreate(e: FormEvent) {
    e.preventDefault()
    if (!name.trim() || create.isPending) return
    create.mutate(
      { name: name.trim(), scope },
      {
        onSuccess: (tok) => {
          setFresh({ name: tok.name, token: tok.token })
          setName('')
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  return (
    <section id="api" className={s.card} tabIndex={-1} aria-labelledby="api-title">
      <h2 id="api-title" className={s.sectionTitle}>{t('adminConsole.api')}</h2>
      <p className="muted small">{t('adminConsole.apiHint')}</p>

      {fresh && (
        <div className={s.tokenReveal} role="status">
          <p className="small">
            <strong>{t('adminConsole.apiCopyNow', { name: fresh.name })}</strong>
          </p>
          <CopySnippet value={fresh.token} />
          <p className="muted small">{t('adminConsole.apiExample')}</p>
          <CopySnippet value={`curl -H "Authorization: Bearer ${fresh.token}" ${origin}/api/posts?sort=top`} />
          <div className={s.actions}>
            <Button type="button" variant="ghost" size="sm" onClick={() => setFresh(null)}>
              {t('adminConsole.apiDone')}
            </Button>
          </div>
        </div>
      )}

      <form className={s.tokenForm} onSubmit={onCreate}>
        <Input
          aria-label={t('adminConsole.apiName')}
          placeholder={t('adminConsole.apiNamePlaceholder')}
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={60}
        />
        <select
          className={`${fieldClass} ${s.tokenScope}`}
          aria-label={t('adminConsole.apiScope')}
          value={scope}
          onChange={(e) => setScope(e.target.value as 'read' | 'write')}
        >
          <option value="read">{t('adminConsole.apiScopeRead')}</option>
          <option value="write">{t('adminConsole.apiScopeWrite')}</option>
        </select>
        <Button type="submit" loading={create.isPending} disabled={!name.trim()}>
          {t('adminConsole.apiCreate')}
        </Button>
      </form>

      {isPending ? (
        <p className="muted small">{t('common.loading')}</p>
      ) : isError ? (
        <p className="error-text small">{t('error.unknown')}</p>
      ) : data.tokens.length === 0 ? (
        <p className="muted small">{t('adminConsole.apiNone')}</p>
      ) : (
        <ul className={s.deliveryList}>
          {data.tokens.map((tok) => (
            <li key={tok.id} className={s.deliveryRow}>
              <span className={s.deliveryMain}>
                <span className={s.deliverySubject}>
                  {tok.name} <code className="muted">{tok.prefix}…</code>
                </span>
                <span className="muted small">
                  {tok.scope === 'write' ? t('adminConsole.apiScopeWrite') : t('adminConsole.apiScopeRead')} ·{' '}
                  {tok.createdBy} ·{' '}
                  {tok.lastUsedAt
                    ? t('adminConsole.apiLastUsed', { when: timeAgo(tok.lastUsedAt) })
                    : t('adminConsole.apiNeverUsed')}
                </span>
              </span>
              <span className={s.tokenActions}>
                {confirmId === tok.id ? (
                  <>
                    <Button
                      type="button"
                      variant="danger"
                      size="sm"
                      loading={revoke.isPending}
                      onClick={() =>
                        revoke.mutate(tok.id, {
                          onSuccess: () => {
                            setConfirmId(null)
                            toast.info(t('adminConsole.apiRevoked'))
                          },
                          onError: (err) => toast.error(err.message),
                        })
                      }
                    >
                      {t('adminConsole.apiRevokeConfirm')}
                    </Button>
                    <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmId(null)}>
                      {t('comment.cancel')}
                    </Button>
                  </>
                ) : (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => setConfirmId(tok.id)}
                    aria-label={t('adminConsole.apiRevokeAria', { name: tok.name })}
                  >
                    {t('adminConsole.apiRevoke')}
                  </Button>
                )}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function ImportCard({ statuses }: { statuses: StatusDef[] }) {
  const t = useT()
  const [ideasName, setIdeasName] = useState('')
  const [commentsName, setCommentsName] = useState('')
  const [ideas, setIdeas] = useState('')
  const [comments, setComments] = useState('')
  const [report, setReport] = useState<ImportReport | null>(null)
  const [imported, setImported] = useState(false)
  const [reading, setReading] = useState(0)
  const readSeq = useRef({ ideas: 0, comments: 0 })
  const preview = usePreviewImport()
  const run = useRunImport()

  async function readFile(
    key: 'ideas' | 'comments',
    file: File | undefined,
    setText: (value: string) => void,
    setName: (value: string) => void,
  ) {
    if (!file) return
    if (file.size > 8_000_000) {
      toast.error(t('adminConsole.importFileTooLarge'))
      return
    }
    const seq = ++readSeq.current[key]
    // A new file invalidates the old preview before its slow read finishes.
    setReport(null)
    setImported(false)
    setReading((n) => n + 1)
    try {
      const text = await file.text()
      if (seq !== readSeq.current[key]) return
      setText(text)
      setName(file.name)
    } catch {
      if (seq === readSeq.current[key]) toast.error(t('error.unknown'))
    } finally {
      setReading((n) => Math.max(0, n - 1))
    }
  }

  function labelFor(slug: string) {
    const status = statuses.find((s) => s.slug === slug)
    return status ? statusText(status.name, status.kind) : slug
  }

  function onPreview() {
    if (preview.isPending || run.isPending || reading > 0) return
    if (!ideas.trim()) {
      toast.error(t('adminConsole.importChooseIdeas'))
      return
    }
    preview.mutate({ ideas, comments }, { onSuccess: setReport, onError: (err) => toast.error(err.message) })
  }

  function onImport() {
    if (run.isPending || preview.isPending || reading > 0) return
    run.mutate(
      { ideas, comments },
      {
        onSuccess: (result) => {
          setReport(result)
          setImported(true)
          setIdeas('')
          setComments('')
          setIdeasName('')
          setCommentsName('')
          toast.info(t('adminConsole.importDone', { ideas: result.ideas, comments: result.comments }))
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  const openStatus = statuses.find((s) => s.kind === 'open')
  const statusesUsed = report ? Object.entries(report.statusCounts) : []
  const unknown = report?.unknownStatuses ? Object.entries(report.unknownStatuses) : []

  return (
    <section id="import" className={s.card} tabIndex={-1} aria-labelledby="import-title">
      <h2 id="import-title" className={s.sectionTitle}>{t('adminConsole.import')}</h2>
      <p className="muted small">{t('adminConsole.importHint')}</p>
      <div className={s.importFiles}>
        <label className={s.fileTile}>
          <input
            className={s.fileInput}
            type="file"
            accept=".csv,text/csv"
            aria-label={t('adminConsole.importIdeasFile')}
            disabled={preview.isPending || run.isPending}
            onChange={(e) => {
              const file = e.target.files?.[0]
              void readFile('ideas', file, setIdeas, setIdeasName)
              e.currentTarget.value = ''
            }}
          />
          <span className={s.fileTitle}>{t('adminConsole.importIdeasFile')}</span>
          <span className={s.fileMeta}>{t('adminConsole.importFileMeta')}</span>
          <span className={ideasName ? s.fileSelected : s.fileAction}>
            {ideasName ? (
              <>
                <CheckIcon size={12} />
                {ideasName}
              </>
            ) : (
              t('adminConsole.importChooseFile')
            )}
          </span>
        </label>
        <label className={s.fileTile}>
          <input
            className={s.fileInput}
            type="file"
            accept=".csv,text/csv"
            aria-label={t('adminConsole.importCommentsFile')}
            disabled={preview.isPending || run.isPending}
            onChange={(e) => {
              const file = e.target.files?.[0]
              void readFile('comments', file, setComments, setCommentsName)
              e.currentTarget.value = ''
            }}
          />
          <span className={s.fileTitle}>{t('adminConsole.importCommentsFile')}</span>
          <span className={s.fileMeta}>{t('adminConsole.importFileMeta')}</span>
          <span className={commentsName ? s.fileSelected : s.fileAction}>
            {commentsName ? (
              <>
                <CheckIcon size={12} />
                {commentsName}
              </>
            ) : (
              t('adminConsole.importChooseFile')
            )}
          </span>
        </label>
      </div>
      <div className={s.templateLinks}>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => downloadFile('ideas-template.csv', IDEAS_TEMPLATE)}
        >
          {t('adminConsole.importIdeasTemplate')}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => downloadFile('comments-template.csv', COMMENTS_TEMPLATE)}
        >
          {t('adminConsole.importCommentsTemplate')}
        </Button>
      </div>
      <div className={s.importActions}>
        <Button
          type="button"
          variant="secondary"
          loading={preview.isPending}
          disabled={!ideas.trim() || reading > 0 || run.isPending}
          onClick={onPreview}
        >
          {t('adminConsole.importPreview')}
        </Button>
        <Button
          type="button"
          loading={run.isPending}
          disabled={
            !report ||
            report.ideas === 0 ||
            imported ||
            reading > 0 ||
            preview.isPending ||
            run.isPending
          }
          onClick={onImport}
        >
          {t('adminConsole.importRun')}
        </Button>
      </div>
      {report && (
        <div className={`${s.importSummary} ${imported ? s.importSummaryDone : ''}`} role="status">
          {!imported && (
            <p className={s.importReady}>
              {t('adminConsole.importReady', { ideas: report.ideas, comments: report.comments })}
            </p>
          )}
          {report.skipped > 0 && (
            <p className="muted small">{t('adminConsole.importSkipped', { n: report.skipped })}</p>
          )}
          {statusesUsed.length > 0 && (
            <p className="muted small">
              {t('adminConsole.importStatuses')}:{' '}
              {statusesUsed.map(([slug, n]) => labelFor(slug) + ' x ' + n).join(', ')}
            </p>
          )}
          {unknown.length > 0 && (
            <p className="muted small">
              {t('adminConsole.importUnknown', {
                status: openStatus ? statusText(openStatus.name, openStatus.kind) : 'Open',
                names: unknown.map(([name, n]) => name + ' (' + n + ')').join(', '),
              })}
            </p>
          )}
          {report.newCategories && report.newCategories.length > 0 && (
            <p className="muted small">
              {t('adminConsole.importNewCategories', { names: report.newCategories.join(', ') })}
            </p>
          )}
          {imported && (
            <>
              <p>{t('adminConsole.importDone', { ideas: report.ideas, comments: report.comments })}</p>
              {((report.categoriesCreated ?? 0) + (report.usersCreated ?? 0) > 0) && (
                <p className="muted small">
                  {t('adminConsole.importCreated', {
                    categories: report.categoriesCreated ?? 0,
                    users: report.usersCreated ?? 0,
                  })}
                </p>
              )}
            </>
          )}
          {report.warnings && report.warnings.length > 0 && (
            <>
              <p className="small">{t('adminConsole.importWarnings')}</p>
              <ul className={s.importWarnings}>
                {report.warnings.map((warning, i) => (
                  <li key={`${i}-${warning}`}>{warning}</li>
                ))}
              </ul>
            </>
          )}
          {report.errors && report.errors.length > 0 && (
            <>
              <p className="small">{t('adminConsole.importErrors')}</p>
              <ul className={s.importErrors}>
                {report.errors.map((error, i) => (
                  <li key={`${i}-${error}`}>{error}</li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
    </section>
  )
}

/** Clipboard access can be missing (plain HTTP) or denied; fall back to a selection copy. */
export async function copyText(value: string): Promise<void> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(value)
      return
    }
  } catch {
    // fall through to the legacy path
  }
  const area = document.createElement('textarea')
  area.value = value
  area.setAttribute('readonly', '')
  area.style.position = 'fixed'
  area.style.top = '-9999px'
  document.body.appendChild(area)
  area.select()
  let copied = false
  try {
    copied = document.execCommand('copy')
  } finally {
    area.remove()
  }
  if (!copied) throw new Error('copy_failed')
}

function CopySnippet({ value }: { value: string }) {
  const t = useT()
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(false), 2000)
    return () => clearTimeout(timer)
  }, [copied])

  function onCopy() {
    void copyText(value)
      .then(() => {
        setCopied(true)
        toast.info(t('common.copied'))
      })
      .catch(() => toast.error(t('error.unknown')))
  }

  return (
    <div className={s.snippetRow}>
      <pre className={s.snippet}>{value}</pre>
      <Button type="button" variant="secondary" size="sm" onClick={onCopy}>
        {copied ? t('common.copied') : t('common.copy')}
      </Button>
    </div>
  )
}

function TeamCard({
  users,
  settings,
  currentUserId,
}: {
  users: AdminUser[]
  settings: AdminSettings
  currentUserId: number
}) {
  const t = useT()
  const setRole = useSetUserRole()
  const [confirmRemoveId, setConfirmRemoveId] = useState<number | null>(null)
  const [adding, setAdding] = useState(false)
  const [query, setQuery] = useState('')
  const adminLimit = settings.adminLimit ?? 0
  const admins = users.filter((u) => u.isAdmin)
  const members = users.filter((u) => !u.isAdmin)
  const match = query.trim().toLowerCase()
  const matches = match
    ? members.filter((u) => `${u.name} ${u.email}`.toLowerCase().includes(match))
    : []
  const adminCount = admins.length
  const seatsFull = settings.plan === 'free' && adminLimit > 0 && adminCount >= adminLimit

  function updateRole(id: number, isAdmin: boolean) {
    setRole.mutate(
      { id, isAdmin },
      {
        onSuccess: () => {
          setConfirmRemoveId(null)
          setQuery('')
          toast.info(t('adminConsole.roleUpdated'))
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  function renderUser(u: AdminUser) {
    const confirming = confirmRemoveId === u.id
    return (
      <div key={u.id} className={s.userBlock}>
        <div className={s.userRow}>
          <Avatar name={u.name || u.email} size="sm" isAdmin={u.isAdmin} />
          <div className={s.userInfo}>
            <div className={s.userName}>
              <span className={s.userNameText}>{u.name || u.email}</span>
              {u.isAdmin && <span className={s.roleBadge}>{t('settings.admin')}</span>}
              {u.id === currentUserId && <span className={s.youBadge}>{t('adminConsole.you')}</span>}
            </div>
            <div className={s.userEmail}>{u.email}</div>
          </div>
          {!confirming && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={setRole.isPending || (!u.isAdmin && seatsFull)}
              title={!u.isAdmin && seatsFull ? t('adminConsole.seatsFull') : undefined}
              onClick={() => {
                if (u.isAdmin) setConfirmRemoveId(u.id)
                else updateRole(u.id, true)
              }}
            >
              {u.isAdmin ? t('adminConsole.removeAdmin') : t('adminConsole.makeAdmin')}
            </Button>
          )}
        </div>
        {confirming && (
          <div className={s.confirm} role="group" aria-label={t('adminConsole.removeAdmin')}>
            <span className={s.confirmText}>
              {t('adminConsole.removeAdminConfirm', { name: u.name || u.email })}
            </span>
            <Button
              type="button"
              variant="danger"
              size="sm"
              loading={setRole.isPending}
              onClick={() => updateRole(u.id, false)}
            >
              {t('adminConsole.yesRemoveAdmin')}
            </Button>
            <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setConfirmRemoveId(null)}>
              {t('comment.cancel')}
            </Button>
          </div>
        )}
      </div>
    )
  }

  return (
    <section id="team" className={s.card} tabIndex={-1} aria-labelledby="team-title">
      <h2 id="team-title" className={s.sectionTitle}>{t('adminConsole.team')}</h2>
      <p className="muted small">{t('adminConsole.teamHint')}</p>
      {settings.plan === 'free' && adminLimit > 0 && (
        <div className={s.plan}>
          <div className={s.planRow}>
            <span className={s.planName}>{t('adminConsole.freePlan')}</span>
            <span className={s.planSeats}>
              {t('adminConsole.freeSeats', { used: adminCount, limit: adminLimit })}
            </span>
          </div>
          <div className={s.planTrack} aria-hidden="true">
            <span
              className={s.planFill}
              style={{ width: `${Math.min(100, (adminCount / adminLimit) * 100)}%` }}
            />
          </div>
          {settings.upgradeUrl && (
            <a href={settings.upgradeUrl} target="_blank" rel="noreferrer">
              {t('adminConsole.upgradeSeats')}
            </a>
          )}
        </div>
      )}
      <div>{admins.map(renderUser)}</div>
      {members.length > 0 && (
        <div className={s.addAdmin}>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            aria-expanded={adding}
            aria-controls="add-admin-panel"
            onClick={() => setAdding((open) => !open)}
          >
            {t('adminConsole.addAdmin')}
          </Button>
          {adding && (
            <div id="add-admin-panel" className={s.addAdminPanel}>
              <Input
                label={t('adminConsole.findMember')}
                placeholder={t('adminConsole.memberSearchPlaceholder')}
                hint={t('adminConsole.memberSearchHint')}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              {seatsFull && <p className="muted small">{t('adminConsole.seatsFullHint')}</p>}
              {match && (
                <div>
                  {matches.length > 0 ? (
                    matches.map(renderUser)
                  ) : (
                    <p className="muted small">{t('adminConsole.noMemberMatch')}</p>
                  )}
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </section>
  )
}
