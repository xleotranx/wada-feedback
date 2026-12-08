import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, Redirect } from 'wouter'
import {
  adminSettingsQuery, adminUsersQuery, apiTokensQuery, deliveriesQuery, meQuery,
  useCreateApiToken, useCreateCategory, useCreateStatus, useDeleteCategory, useDeleteStatus,
  usePreviewImport, useRenameStatus, useRetryMail, useRevokeApiToken, useRunImport,
  useSendDigestPreview, useSetLogo, useSetUserRole, useTestWebhook, useUpdateAdminSettings, useUpdateCategory,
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
import { accentTokens } from '../brand'
import { statusText, useT, type MessageKey } from '../i18n'
import { useDocumentTitle } from '../router'
import { useUnsavedChanges } from '../useUnsavedChanges'
import s from './admin.module.css'

type SettingsTab = 'general' | 'access' | 'integrations'
const SETTINGS_TABS: Array<{ id: SettingsTab; label: MessageKey }> = [
  { id: 'general', label: 'adminConsole.tabGeneral' },
  { id: 'access', label: 'adminConsole.tabAccess' },
  { id: 'integrations', label: 'adminConsole.tabIntegrations' },
]
function tabForHash(hash: string): SettingsTab {
  if (hash === 'access') return 'access'
  if (hash === 'integrations' || hash === 'notifications' || hash === 'import' || hash === 'export' || hash === 'deliveries' || hash === 'api') return 'integrations'
  return 'general'
}
const SECTION_TITLES = { workspace: 'adminConsole.branding', notifications: 'adminConsole.notifications', access: 'adminConsole.access' } as const
type Section = keyof typeof SECTION_TITLES
const ACCENT_PRESETS = ['#4f46e5', '#0ea5e9', '#0f766e', '#16a34a', '#ea580c', '#e11d48', '#9333ea', '#111827']
const IDEAS_TEMPLATE = 'title,body,status,category,votes,author_email,author_name,response,created_at\n"Dark mode","Easier on the eyes at night.","planned","Design",12,"customer@example.com","Lan","We are on it.","2025-01-02"\n'
const COMMENTS_TEMPLATE = 'post_title,body,author_email,author_name,created_at\n"Dark mode","Please ship this.","teammate@example.com","Minh","2025-01-03"\n'
const onErr = (e: Error) => toast.error(e.message)

export function AdminPage() {
  const t = useT(), { data: me } = useSuspenseQuery(meQuery)
  useDocumentTitle(t('adminConsole.pageTitle'))
  if (!me.user) return <Redirect to="/signin?redirect=/admin/settings" replace />
  if (!me.user.isAdmin) {
    return (
      <>
        <h1 className="visually-hidden">{t('adminConsole.pageTitle')}</h1>
        <EmptyState title={t('error.forbidden')} body={t('adminConsole.forbiddenBody')}
          action={<Link href="/" className="back"><ArrowLeftIcon size={14} /><span>{t('common.allIdeas')}</span></Link>} />
      </>
    )
  }
  return <AdminContent categories={me.site?.categories ?? []} statuses={me.site?.statuses ?? []} currentUserId={me.user.id} />
}

const Toggle = ({ checked, onChange, label, hint }: { checked: boolean; onChange: (v: boolean) => void; label: string; hint?: string }) => (
  <label className={s.toggle}>
    <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} />
    <span className={s.toggleText}><span>{label}</span>{hint && <span className="muted small">{hint}</span>}</span>
  </label>
)

const ConfirmBar = ({ label, text, confirmText, cancelText, loading, disabled, onConfirm, onCancel }: {
  label: string; text: string; confirmText: string; cancelText: string; loading?: boolean; disabled?: boolean; onConfirm: () => void; onCancel: () => void
}) => (
  <div className={s.confirm} role="group" aria-label={label}>
    <span className={s.confirmText}>{text}</span>
    <Button type="button" variant="danger" size="sm" loading={loading} disabled={disabled} onClick={onConfirm}>{confirmText}</Button>
    <Button type="button" variant="ghost" size="sm" autoFocus onClick={onCancel}>{cancelText}</Button>
  </div>
)

const Card = ({ id, title, children }: { id: string; title: string; children: ReactNode }) => (
  <section id={id} className={s.card} tabIndex={-1} aria-labelledby={`${id}-title`}>
    <h2 id={`${id}-title`} className={s.sectionTitle}>{title}</h2>
    {children}
  </section>
)

function AdminContent({ categories, statuses, currentUserId }: { categories: Category[]; statuses: StatusDef[]; currentUserId: number }) {
  const t = useT(), { data: settings } = useSuspenseQuery(adminSettingsQuery), { data: users } = useSuspenseQuery(adminUsersQuery)
  const [tab, setTab] = useState<SettingsTab>(() => tabForHash(window.location.hash.slice(1)))
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([])
  const sections = useAdminSettingsSections(settings)

  useEffect(() => {
    const syncFromHash = () => {
      const h = window.location.hash.slice(1)
      setTab(tabForHash(h))
      if (h) requestAnimationFrame(() => document.getElementById(h)?.scrollIntoView({ block: 'start' }))
    }
    syncFromHash()
    window.addEventListener('hashchange', syncFromHash)
    return () => window.removeEventListener('hashchange', syncFromHash)
  }, [])

  const selectTab = (next: SettingsTab) => {
    setTab(next)
    window.history.replaceState(null, '', next === 'general' ? window.location.pathname : `#${next}`)
  }

  return (
    <div className={`${s.page} wide`}>
      <AdminTabs />
      <header className="page-head"><h1>{t('adminConsole.pageTitle')}</h1><p className="lead">{t('adminConsole.lead')}</p></header>
      <div className={s.subTabs} role="tablist" aria-label={t('adminConsole.pageTitle')}>
        {SETTINGS_TABS.map((item, idx) => (
          <button key={item.id} ref={(el) => { tabRefs.current[idx] = el }} id={`tab-${item.id}`} type="button" role="tab"
            aria-selected={tab === item.id} aria-controls={`panel-${item.id}`} tabIndex={tab === item.id ? 0 : -1}
            className={`${s.subTab} ${tab === item.id ? s.subTabActive : ''}`}
            onClick={() => selectTab(item.id)}
            onKeyDown={(e) => {
              const last = SETTINGS_TABS.length - 1
              const target = e.key === 'ArrowRight' ? (idx + 1) % SETTINGS_TABS.length
                : e.key === 'ArrowLeft' ? (idx - 1 + SETTINGS_TABS.length) % SETTINGS_TABS.length
                  : e.key === 'Home' ? 0 : e.key === 'End' ? last : -1
              if (target < 0) return
              e.preventDefault(); selectTab(SETTINGS_TABS[target]!.id); tabRefs.current[target]?.focus()
            }}>
            <span>{t(item.label)}</span>
            {sections.dirty[item.id] && <span className={s.dirtyDot} aria-hidden="true" />}
          </button>
        ))}
      </div>
      <div id="panel-general" role="tabpanel" aria-labelledby="tab-general" hidden={tab !== 'general'} className={s.content}>
        {sections.workspace}
        <CategoriesCard categories={categories} />
        <StatusesCard statuses={statuses} />
        <TeamCard users={users} settings={settings} currentUserId={currentUserId} />
      </div>
      <div id="panel-access" role="tabpanel" aria-labelledby="tab-access" hidden={tab !== 'access'} className={s.content}>
        {sections.access}
      </div>
      <div id="panel-integrations" role="tabpanel" aria-labelledby="tab-integrations" hidden={tab !== 'integrations'} className={s.content}>
        {sections.notifications}
        <ApiTokensCard />
        <ImportCard statuses={statuses} />
        <ExportCard />
        <DeliveriesCard />
      </div>
    </div>
  )
}

function useAdminSettingsSections(initial: AdminSettings) {
  const t = useT()
  const [base, setBase] = useState(initial)
  const [f, setF] = useState(() => ({ ...initial, webhookSecret: '', clearSecret: false }))
  const [conflict, setConflict] = useState(false)
  const [savingSection, setSavingSection] = useState<Section | null>(null)
  const [errorSection, setErrorSection] = useState<Section | null>(null)
  useEffect(() => { if (conflict) setBase((b) => ({ ...b, version: initial.version })) }, [conflict, initial.version])

  const patch = (p: Partial<typeof f>) => setF((cur) => ({ ...cur, ...p }))
  const save = useUpdateAdminSettings(), testWh = useTestWebhook(), digestPreview = useSendDigestPreview()
  const webhookDirty = f.webhookUrl !== base.webhookUrl || f.webhookSecret.trim() !== '' || f.clearSecret
  const sectionDirty: Record<Section, boolean> = {
    workspace: f.siteName !== base.siteName || f.heroTitle !== base.heroTitle || f.heroLead !== base.heroLead || f.accentColor !== base.accentColor,
    notifications: webhookDirty || f.notifyAdminsNewPost !== base.notifyAdminsNewPost || f.weeklyDigest !== base.weeklyDigest,
    access: f.privateBoard !== base.privateBoard || f.allowedDomains !== base.allowedDomains || f.embedOrigins !== base.embedOrigins,
  }
  useUnsavedChanges(sectionDirty.workspace || sectionDirty.notifications || sectionDirty.access, t('common.unsavedLeave'))
  const origin = typeof window !== 'undefined' ? window.location.origin : ''

  function saveSection(section: Section) {
    if (save.isPending) return
    const fields = section === 'workspace' ? { siteName: f.siteName, heroTitle: f.heroTitle, heroLead: f.heroLead, accentColor: f.accentColor }
      : section === 'notifications' ? {
        webhookUrl: f.webhookUrl, ...(f.webhookSecret.trim() ? { webhookSecret: f.webhookSecret.trim() } : f.clearSecret ? { webhookSecret: '' } : {}),
        notifyAdminsNewPost: f.notifyAdminsNewPost, weeklyDigest: f.weeklyDigest,
      } : { privateBoard: f.privateBoard, allowedDomains: f.allowedDomains, embedOrigins: f.embedOrigins }
    setSavingSection(section); setErrorSection(null)
    save.mutate({ ...fields, version: base.version }, {
      onSuccess: (next) => {
        setBase(next)
        if (section === 'workspace') patch({ siteName: next.siteName, heroTitle: next.heroTitle, heroLead: next.heroLead, accentColor: next.accentColor })
        else if (section === 'notifications') patch({ webhookUrl: next.webhookUrl, notifyAdminsNewPost: next.notifyAdminsNewPost, weeklyDigest: next.weeklyDigest, webhookSecret: '', clearSecret: false })
        else patch({ privateBoard: next.privateBoard, allowedDomains: next.allowedDomains, embedOrigins: next.embedOrigins })
        setConflict(false); toast.info(t('adminConsole.sectionSaved'))
      },
      onError: (err) => { if (err instanceof ApiError && err.status === 409) setConflict(true); setErrorSection(section); toast.error(err.message) },
      onSettled: () => setSavingSection(null),
    })
  }

  const footer = (sec: Section, disabled = false) => {
    const isDirty = sectionDirty[sec], showError = errorSection === sec && save.error
    return (
      <div className={`${s.sectionFooter} ${isDirty ? s.sectionFooterDirty : ''}`}>
        <span className="small muted" role={showError ? 'alert' : 'status'}>
          {showError ? <span className="error-text">{save.error?.message}{conflict && <> {t('adminConsole.settingsConflict')}</>}</span>
            : isDirty ? t('adminConsole.sectionUnsaved') : null}
        </span>
        <Button type="submit" size="sm" loading={savingSection === sec} disabled={!isDirty || disabled}
          aria-label={t('adminConsole.saveSection', { section: t(SECTION_TITLES[sec]) })}>{t('common.saveChanges')}</Button>
      </div>
    )
  }
  const submit = (sec: Section) => (e: FormEvent) => { e.preventDefault(); saveSection(sec) }

  return {
    dirty: { general: sectionDirty.workspace, access: sectionDirty.access, integrations: sectionDirty.notifications },
    workspace: (
      <section id="workspace" className={s.card} tabIndex={-1} aria-labelledby="workspace-title">
        <form className={s.sectionForm} onSubmit={submit('workspace')}>
          <h2 id="workspace-title" className={s.sectionTitle}>{t('adminConsole.branding')}</h2>
          <Input label={t('adminConsole.siteName')} value={f.siteName} onChange={(e) => patch({ siteName: e.target.value })} maxLength={60} required />
          <Input label={t('adminConsole.heroTitle')} placeholder={t('board.heroTitle')} value={f.heroTitle} onChange={(e) => patch({ heroTitle: e.target.value })} maxLength={120} />
          <Input label={t('adminConsole.heroLead')} placeholder={t('board.heroLead')} value={f.heroLead} onChange={(e) => patch({ heroLead: e.target.value })} maxLength={240} />
          <div className={s.preview} aria-hidden="true">
            <span className={s.previewLabel}>{t('adminConsole.preview')}</span>
            <p className={s.previewTitle}>{f.heroTitle.trim() || t('board.heroTitle')}</p>
            <p className={s.previewLead}>{f.heroLead.trim() || t('board.heroLead')}</p>
          </div>
          <AccentField value={f.accentColor} onChange={(accentColor) => patch({ accentColor })} />
          {footer('workspace', !f.siteName.trim())}
        </form>
        <LogoField logoUrl={base.logoUrl} onChange={(next) => setBase((b) => ({ ...b, logoUrl: next.logoUrl }))} />
      </section>
    ),
    notifications: (
      <section id="notifications" className={s.card} tabIndex={-1} aria-labelledby="notifications-title">
        <form className={s.sectionForm} onSubmit={submit('notifications')}>
          <h2 id="notifications-title" className={s.sectionTitle}>{t('adminConsole.notifications')}</h2>
          {base.mailFailed > 0 && <p className="error-text small" role="alert">{t('adminConsole.mailFailed', { n: base.mailFailed })}</p>}
          <Toggle checked={f.notifyAdminsNewPost} onChange={(notifyAdminsNewPost) => patch({ notifyAdminsNewPost })} label={t('adminConsole.notifyAdmins')} hint={t('adminConsole.notifyAdminsHint')} />
          <Toggle checked={f.weeklyDigest} onChange={(weeklyDigest) => patch({ weeklyDigest })} label={t('adminConsole.weeklyDigest')} hint={t('adminConsole.weeklyDigestHint')} />
          <div className={s.actions}>
            <Button type="button" variant="secondary" size="sm" loading={digestPreview.isPending}
              onClick={() => digestPreview.mutate(undefined, { onSuccess: () => toast.info(t('adminConsole.digestPreviewSent')), onError: onErr })}>
              {t('adminConsole.digestPreview')}
            </Button>
          </div>
          <Input label={t('adminConsole.webhookUrl')} placeholder="https://hooks.slack.com/services/..." value={f.webhookUrl}
            onChange={(e) => patch({ webhookUrl: e.target.value })} hint={t('adminConsole.webhookHint')} />
          <Input label={t('adminConsole.webhookSecret')} type="password" placeholder={base.webhookSecretSet ? '••••••••' : ''} value={f.webhookSecret}
            onChange={(e) => patch({ webhookSecret: e.target.value, ...(e.target.value ? { clearSecret: false } : {}) })} hint={t('adminConsole.webhookSecretHint')} disabled={f.clearSecret} />
          {base.webhookSecretSet && <Toggle checked={f.clearSecret} onChange={(clearSecret) => patch({ clearSecret, ...(clearSecret ? { webhookSecret: '' } : {}) })} label={t('adminConsole.webhookClear')} />}
          <div className={s.actions}>
            {webhookDirty && <span className="muted small">{t('adminConsole.webhookSaveFirst')}</span>}
            <Button type="button" variant="secondary" size="sm" loading={testWh.isPending} disabled={!f.webhookUrl.trim() || webhookDirty}
              onClick={() => testWh.mutate(undefined, { onSuccess: () => toast.info(t('adminConsole.webhookTestOk')), onError: onErr })}>
              {t('adminConsole.webhookTest')}
            </Button>
          </div>
          {footer('notifications')}
        </form>
      </section>
    ),
    access: (
      <section id="access" className={s.card} tabIndex={-1} aria-labelledby="access-title">
        <form className={s.sectionForm} onSubmit={submit('access')}>
          <h2 id="access-title" className={s.sectionTitle}>{t('adminConsole.access')}</h2>
          <Toggle checked={f.privateBoard} onChange={(privateBoard) => patch({ privateBoard })} label={t('adminConsole.privateBoard')} hint={t('adminConsole.privateBoardHint')} />
          <Input label={t('adminConsole.allowedDomains')} placeholder="company.com, acme.vn" value={f.allowedDomains} onChange={(e) => patch({ allowedDomains: e.target.value })} hint={t('adminConsole.allowedDomainsHint')} />
          <Input label={t('adminConsole.embedOrigins')} placeholder="https://app.example.com" value={f.embedOrigins} onChange={(e) => patch({ embedOrigins: e.target.value })} hint={t('adminConsole.embedOriginsHint')} />
          <div className={s.subsection}>
            <h3 className={s.subsectionTitle}>{t('adminConsole.embed')}</h3>
            <p className="muted small">{t('adminConsole.embedHint')}</p>
            <CopySnippet value={`<script src="${origin}/widget.js" defer></script>`} />
            <p className="muted small">{t('adminConsole.directLinkHint')}</p>
            <CopySnippet value={`${origin}/new`} />
          </div>
          {footer('access')}
        </form>
      </section>
    ),
  }
}

function AccentField({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const t = useT(), current = value || '#4f46e5', tokens = accentTokens(current, 'light')
  return (
    <fieldset className={s.accentField}>
      <legend className={s.fieldLegend}>{t('adminConsole.accent')}</legend>
      <div className={s.swatches}>
        {ACCENT_PRESETS.map((hex) => (
          <button key={hex} type="button" className={`${s.swatch} ${current === hex ? s.swatchActive : ''}`} style={{ background: hex }}
            aria-label={hex} aria-pressed={current === hex} onClick={() => onChange(hex === '#4f46e5' ? '' : hex)} />
        ))}
        <label className={s.customColor}>
          <input type="color" value={current} onChange={(e) => onChange(e.target.value.toLowerCase())} aria-label={t('adminConsole.accentCustom')} />
          <code>{current}</code>
        </label>
      </div>
      <p className="muted small">{t('adminConsole.accentHint')}</p>
      {tokens && (
        <div className={s.accentPreview} aria-hidden="true">
          <span className={s.accentButton} style={{ background: tokens.accent, color: tokens.contrast }}>{t('adminConsole.accentSample')}</span>
          <span style={{ color: tokens.accent }}>{t('adminConsole.accentLink')}</span>
        </div>
      )}
    </fieldset>
  )
}

function LogoField({ logoUrl, onChange }: { logoUrl: string; onChange: (next: AdminSettings) => void }) {
  const t = useT(), setLogo = useSetLogo(), inputRef = useRef<HTMLInputElement>(null)
  const send = (file: File | null) => setLogo.mutate(file, {
    onSuccess: (next) => { onChange(next); toast.info(file ? t('adminConsole.logoSaved') : t('adminConsole.logoRemoved')) }, onError: onErr,
  })
  return (
    <div className={s.logoField}>
      <h3 className={s.subsectionTitle}>{t('adminConsole.logo')}</h3>
      <div className={s.logoRow}>
        <div className={s.logoBox}>{logoUrl ? <img src={logoUrl} alt={t('adminConsole.logoCurrent')} /> : <span className="muted small">{t('adminConsole.logoNone')}</span>}</div>
        <div className={s.actions}>
          <input ref={inputRef} type="file" accept="image/png,image/jpeg,image/gif" hidden
            onChange={(e) => { const file = e.target.files?.[0]; e.target.value = ''; if (file) send(file) }} />
          {logoUrl && <Button type="button" variant="ghost" size="sm" disabled={setLogo.isPending} onClick={() => send(null)}>{t('adminConsole.logoRemove')}</Button>}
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
  const t = useT(), [newName, setNewName] = useState(''), create = useCreateCategory(), update = useUpdateCategory(), del = useDeleteCategory()
  return (
    <Card id="topics" title={t('adminConsole.categories')}>
      <div className={s.catList}>
        {categories.map((cat) => (
          <CategoryRow key={`${cat.id}:${cat.name}`} cat={cat}
            onSave={(name) => update.mutate({ id: cat.id, name, position: cat.position }, { onSuccess: () => toast.info(t('post.saved')), onError: onErr })}
            onDelete={() => del.mutate(cat.id, { onSuccess: () => toast.info(t('adminConsole.categoryDeleted')), onError: onErr })} />
        ))}
      </div>
      <form className={s.inlineForm} onSubmit={(e) => {
        e.preventDefault(); if (!newName.trim() || create.isPending) return
        create.mutate(newName, { onSuccess: () => { setNewName(''); toast.info(t('adminConsole.categoryAdded')) }, onError: onErr })
      }}>
        <div className={s.inlineGrow}><Input label={t('adminConsole.newCategory')} placeholder={t('adminConsole.newCategoryPlaceholder')} value={newName} onChange={(e) => setNewName(e.target.value)} maxLength={40} /></div>
        <Button type="submit" loading={create.isPending} disabled={!newName.trim()}>{t('adminConsole.addCategory')}</Button>
      </form>
    </Card>
  )
}

function CategoryRow({ cat, onSave, onDelete }: { cat: Category; onSave: (n: string) => void; onDelete: () => void }) {
  const t = useT(), [name, setName] = useState(cat.name), [confirmDelete, setConfirmDelete] = useState(false)
  const dirty = name.trim() !== '' && name.trim() !== cat.name
  return (
    <div className={s.catItem}>
      <div className={s.catRow}>
        <span className={s.editHint} aria-hidden="true"><PencilIcon size={12} /></span>
        <input className={s.nameInput} value={name} onChange={(e) => setName(e.target.value)} maxLength={40} aria-label={cat.name} />
        <span className={s.slug}>{cat.slug}</span>
        {dirty && <Button type="button" variant="secondary" size="sm" onClick={() => onSave(name)}>{t('common.save')}</Button>}
        {!confirmDelete && <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmDelete(true)}>{t('common.delete')}</Button>}
      </div>
      {confirmDelete && <ConfirmBar label={t('comment.confirmGroup')} text={t('adminConsole.categoryDeleteConfirm', { name: cat.name })}
        confirmText={t('comment.yesDelete')} cancelText={t('comment.cancel')} onConfirm={() => { setConfirmDelete(false); onDelete() }} onCancel={() => setConfirmDelete(false)} />}
    </div>
  )
}

function StatusesCard({ statuses }: { statuses: StatusDef[] }) {
  const t = useT(), [newName, setNewName] = useState(''), [newKind, setNewKind] = useState<StatusKind>('open')
  const create = useCreateStatus(), rename = useRenameStatus(), del = useDeleteStatus()
  const hasSingleton = STATUS_KINDS.some((k) => statuses.filter((st) => st.kind === k).length === 1)
  return (
    <Card id="statuses" title={t('adminConsole.statuses')}>
      <p className="muted small">{t('adminConsole.statusesHint')}</p>
      <div className={s.stageList}>
        {STATUS_KINDS.map((kind) => {
          const group = statuses.filter((st) => st.kind === kind)
          if (!group.length) return null
          return (
            <div key={kind} className={s.stage}>
              <h3 className={s.stageTitle}>{t(`status.${kind}`)}</h3>
              <div className={s.catList}>
                {group.map((st) => (
                  <StatusRow key={`${st.slug}:${st.name}`} status={st} statuses={statuses}
                    onRename={(name) => rename.mutate({ slug: st.slug, name }, { onSuccess: () => toast.info(t('adminConsole.statusSaved')), onError: onErr })}
                    onDelete={(moveTo) => del.mutate({ slug: st.slug, moveTo }, { onSuccess: () => toast.info(t('adminConsole.statusDeleted')), onError: onErr })} />
                ))}
              </div>
            </div>
          )
        })}
      </div>
      {hasSingleton && <p className="muted small">{t('adminConsole.statusesKeepOne')}</p>}
      <form className={s.inlineForm} onSubmit={(e) => {
        e.preventDefault(); if (!newName.trim() || create.isPending) return
        create.mutate({ name: newName, kind: newKind }, { onSuccess: () => { setNewName(''); toast.info(t('adminConsole.statusAdded')) }, onError: onErr })
      }}>
        <div className={s.inlineGrow}><Input label={t('adminConsole.newStatus')} placeholder={t('adminConsole.newStatusPlaceholder')} value={newName} onChange={(e) => setNewName(e.target.value)} maxLength={40} /></div>
        <div>
          <label className={s.selectLabel} htmlFor="new-status-kind">{t('adminConsole.statusStage')}</label>
          <select id="new-status-kind" className={fieldClass} value={newKind} onChange={(e) => setNewKind(e.target.value as StatusKind)}>
            {STATUS_KINDS.map((k) => <option key={k} value={k}>{t(`status.${k}`)}</option>)}
          </select>
        </div>
        <Button type="submit" loading={create.isPending} disabled={!newName.trim()}>{t('adminConsole.addStatus')}</Button>
      </form>
    </Card>
  )
}

function StatusRow({ status, statuses, onRename, onDelete }: { status: StatusDef; statuses: StatusDef[]; onRename: (n: string) => void; onDelete: (m: string) => void }) {
  const t = useT(), shown = status.name || t(`status.${status.kind}`)
  const [name, setName] = useState(shown), [confirmDelete, setConfirmDelete] = useState(false)
  const alts = statuses.filter((st) => st.kind === status.kind && st.slug !== status.slug)
  const [moveTo, setMoveTo] = useState(alts[0]?.slug ?? '')
  const target = alts.some((a) => a.slug === moveTo) ? moveTo : alts[0]?.slug ?? ''
  return (
    <div className={s.catItem}>
      <div className={s.catRow}>
        <span className={s.editHint} aria-hidden="true"><PencilIcon size={12} /></span>
        <input className={s.nameInput} value={name} onChange={(e) => setName(e.target.value)} maxLength={40} aria-label={shown} />
        <span className={s.slug}>{status.slug}</span>
        <span className={s.statusCount}>{t('adminConsole.statusIdeas', { n: status.postCount })}</span>
        {name.trim() !== '' && name.trim() !== shown && <Button type="button" variant="secondary" size="sm" onClick={() => onRename(name.trim())}>{t('common.save')}</Button>}
        {!confirmDelete && alts.length > 0 && <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmDelete(true)}>{t('common.delete')}</Button>}
      </div>
      {confirmDelete && (
        <div className={s.confirm} role="group" aria-label={t('comment.confirmGroup')}>
          <span className={s.confirmText}>{t('adminConsole.statusDeleteConfirm', { name: shown, n: status.postCount })}</span>
          <select className={fieldClass} aria-label={t('adminConsole.statusMoveTo')} value={target} onChange={(e) => setMoveTo(e.target.value)}>
            {alts.map((a) => <option key={a.slug} value={a.slug}>{a.name || t(`status.${a.kind}`)}</option>)}
          </select>
          <Button type="button" variant="danger" size="sm" disabled={!target} onClick={() => { setConfirmDelete(false); onDelete(target) }}>{t('comment.yesDelete')}</Button>
          <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setConfirmDelete(false)}>{t('comment.cancel')}</Button>
        </div>
      )}
    </div>
  )
}

function downloadFile(name: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }))
  const link = Object.assign(document.createElement('a'), { href: url, download: name })
  document.body.appendChild(link); link.click(); link.remove(); setTimeout(() => URL.revokeObjectURL(url), 0)
}

function ExportCard() {
  const t = useT()
  return (
    <Card id="export" title={t('adminConsole.export')}>
      <p className="muted small">{t('adminConsole.exportHint')}</p>
      <div className={s.templateLinks}>
        <a className={buttonClass('secondary', false, 'sm')} href="/api/admin/export?kind=ideas" download>{t('adminConsole.exportIdeas')}</a>
        <a className={buttonClass('secondary', false, 'sm')} href="/api/admin/export?kind=comments" download>{t('adminConsole.exportComments')}</a>
      </div>
    </Card>
  )
}

function DeliveryList({ items }: { items: Array<{ key: string | number; dot?: string; subject: ReactNode; meta: ReactNode; error?: string }> }) {
  const t = useT()
  if (!items.length) return <p className="muted small">{t('adminConsole.deliveriesNone')}</p>
  return (
    <ul className={s.deliveryList}>
      {items.map((it) => (
        <li key={it.key} className={s.deliveryRow}>
          <span className={it.dot} aria-hidden />
          <span className={s.deliveryMain}>
            <span className={s.deliverySubject}>{it.subject}</span>
            <span className="muted small">{it.meta}</span>
            {it.error && <span className={s.deliveryError}>{it.error}</span>}
          </span>
        </li>
      ))}
    </ul>
  )
}

function DeliveriesCard() {
  const t = useT(), { data, isPending, isError, refetch, isFetching } = useQuery(deliveriesQuery), retry = useRetryMail()
  return (
    <section id="deliveries" className={s.card} tabIndex={-1} aria-labelledby="deliveries-title">
      <div className={s.cardHead}>
        <h2 id="deliveries-title" className={s.sectionTitle}>{t('adminConsole.deliveries')}</h2>
        <Button type="button" variant="ghost" size="sm" loading={isFetching} onClick={() => void refetch()}>{t('adminConsole.deliveriesRefresh')}</Button>
      </div>
      <p className="muted small">{t('adminConsole.deliveriesHint')}</p>
      {isPending ? <p className="muted small">{t('common.loading')}</p> : isError ? <p className="error-text small">{t('error.unknown')}</p> : (
        <>
          <h3 className={s.subsectionTitle}>{t('adminConsole.mailQueue', { n: data.mailQueue.length })}</h3>
          {data.mailQueue.length === 0 ? <p className="muted small">{t('adminConsole.mailQueueEmpty')}</p> : (
            <>
              <DeliveryList items={data.mailQueue.map((m) => ({
                key: m.id, dot: m.attempts > 0 ? s.dotFail : s.dotWait, subject: m.subject, error: m.lastError,
                meta: <>{m.to} · {m.attempts > 0 ? t('adminConsole.mailRetrying', { n: m.attempts, when: timeAgo(m.createdAt) }) : t('adminConsole.mailWaiting')}</>,
              }))} />
              <div className={s.actions}>
                <Button type="button" variant="secondary" size="sm" loading={retry.isPending}
                  onClick={() => retry.mutate(undefined, { onSuccess: () => toast.info(t('adminConsole.mailRetryQueued')), onError: onErr })}>{t('adminConsole.mailRetryNow')}</Button>
              </div>
            </>
          )}
          <h3 className={s.subsectionTitle}>{t('adminConsole.mailRecent')}</h3>
          <DeliveryList items={data.mailRecent.slice(0, 15).map((m, i) => ({
            key: i, dot: m.ok ? s.dotOk : s.dotFail, subject: m.subject, error: m.error,
            meta: <>{m.to} · {m.ok ? t('adminConsole.deliveredOk') : t('adminConsole.deliveredFail')} · {timeAgo(m.at)}</>,
          }))} />
          <h3 className={s.subsectionTitle}>{t('adminConsole.webhookRecent')}</h3>
          <DeliveryList items={data.webhooks.slice(0, 15).map((w, i) => ({
            key: i, dot: w.ok ? s.dotOk : s.dotFail, subject: <><code>{w.event}</code> → {w.host}</>, error: w.error,
            meta: <>{w.ok ? t('adminConsole.deliveredOk') : t('adminConsole.deliveredFail')} · {timeAgo(w.at)}{w.attempts > 1 && <> · {t('adminConsole.attempts', { n: w.attempts })}</>}</>,
          }))} />
        </>
      )}
    </section>
  )
}

function ApiTokensCard() {
  const t = useT(), { data, isPending, isError } = useQuery(apiTokensQuery), create = useCreateApiToken(), revoke = useRevokeApiToken()
  const [name, setName] = useState(''), [scope, setScope] = useState<'read' | 'write'>('read')
  const [fresh, setFresh] = useState<{ name: string; token: string } | null>(null), [confirmId, setConfirmId] = useState<number | null>(null)
  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  return (
    <Card id="api" title={t('adminConsole.api')}>
      <p className="muted small">{t('adminConsole.apiHint')}</p>
      {fresh && (
        <div className={s.tokenReveal} role="status">
          <p className="small"><strong>{t('adminConsole.apiCopyNow', { name: fresh.name })}</strong></p>
          <CopySnippet value={fresh.token} />
          <p className="muted small">{t('adminConsole.apiExample')}</p>
          <CopySnippet value={`curl -H "Authorization: Bearer ${fresh.token}" ${origin}/api/posts?sort=top`} />
          <div className={s.actions}><Button type="button" variant="ghost" size="sm" onClick={() => setFresh(null)}>{t('adminConsole.apiDone')}</Button></div>
        </div>
      )}
      <form className={s.tokenForm} onSubmit={(e) => {
        e.preventDefault(); if (!name.trim() || create.isPending) return
        create.mutate({ name: name.trim(), scope }, { onSuccess: (tok) => { setFresh({ name: tok.name, token: tok.token }); setName('') }, onError: onErr })
      }}>
        <Input label={t('adminConsole.apiName')} placeholder={t('adminConsole.apiNamePlaceholder')} value={name} onChange={(e) => setName(e.target.value)} maxLength={60} />
        <div>
          <label className={s.selectLabel} htmlFor="api-token-scope">{t('adminConsole.apiScope')}</label>
          <select id="api-token-scope" className={fieldClass} value={scope} onChange={(e) => setScope(e.target.value as 'read' | 'write')}>
            <option value="read">{t('adminConsole.apiScopeRead')}</option><option value="write">{t('adminConsole.apiScopeWrite')}</option>
          </select>
        </div>
        <div className={s.actions}><Button type="submit" loading={create.isPending} disabled={!name.trim()}>{t('adminConsole.apiCreate')}</Button></div>
      </form>
      {isPending ? <p className="muted small">{t('common.loading')}</p> : isError ? <p className="error-text small">{t('error.unknown')}</p>
        : !data.tokens.length ? <p className="muted small">{t('adminConsole.apiNone')}</p> : (
          <ul className={s.deliveryList}>
            {data.tokens.map((tok) => (
              <li key={tok.id} className={s.deliveryRow}>
                <span className={s.deliveryMain}>
                  <span className={s.deliverySubject}>{tok.name} <code className="muted">{tok.prefix}…</code></span>
                  <span className="muted small">
                    {tok.scope === 'write' ? t('adminConsole.apiScopeWrite') : t('adminConsole.apiScopeRead')} · {tok.createdBy} ·{' '}
                    {tok.lastUsedAt ? t('adminConsole.apiLastUsed', { when: timeAgo(tok.lastUsedAt) }) : t('adminConsole.apiNeverUsed')}
                  </span>
                </span>
                <span className={s.tokenActions}>
                  {confirmId === tok.id ? (
                    <>
                      <Button type="button" variant="danger" size="sm" loading={revoke.isPending} onClick={() => revoke.mutate(tok.id, {
                        onSuccess: () => { setConfirmId(null); toast.info(t('adminConsole.apiRevoked')) }, onError: onErr,
                      })}>{t('adminConsole.apiRevokeConfirm')}</Button>
                      <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmId(null)}>{t('comment.cancel')}</Button>
                    </>
                  ) : <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmId(tok.id)} aria-label={t('adminConsole.apiRevokeAria', { name: tok.name })}>{t('adminConsole.apiRevoke')}</Button>}
                </span>
              </li>
            ))}
          </ul>
        )}
    </Card>
  )
}

function ImportCard({ statuses }: { statuses: StatusDef[] }) {
  const t = useT()
  const [ideasName, setIdeasName] = useState(''), [commentsName, setCommentsName] = useState('')
  const [ideas, setIdeas] = useState(''), [comments, setComments] = useState('')
  const [report, setReport] = useState<ImportReport | null>(null), [imported, setImported] = useState(false), [reading, setReading] = useState(0)
  const readSeq = useRef({ ideas: 0, comments: 0 }), preview = usePreviewImport(), run = useRunImport()

  async function readFile(key: 'ideas' | 'comments', file: File | undefined, setText: (v: string) => void, setName: (v: string) => void) {
    if (!file) return
    if (file.size > 8_000_000) { toast.error(t('adminConsole.importFileTooLarge')); return }
    const seq = ++readSeq.current[key]; setReport(null); setImported(false); setReading((n) => n + 1)
    try { const text = await file.text(); if (seq === readSeq.current[key]) { setText(text); setName(file.name) } }
    catch { if (seq === readSeq.current[key]) toast.error(t('error.unknown')) }
    finally { setReading((n) => Math.max(0, n - 1)) }
  }
  const labelFor = (slug: string) => { const st = statuses.find((x) => x.slug === slug); return st ? statusText(st.name, st.kind) : slug }
  const openStatus = statuses.find((st) => st.kind === 'open')
  const statusesUsed = report ? Object.entries(report.statusCounts) : []
  const unknown = report?.unknownStatuses ? Object.entries(report.unknownStatuses) : []
  const tile = (key: 'ideas' | 'comments', label: string, selectedName: string, setText: (v: string) => void, setName: (v: string) => void) => (
    <label className={s.fileTile}>
      <input className={s.fileInput} type="file" accept=".csv,text/csv" aria-label={label} disabled={preview.isPending || run.isPending}
        onChange={(e) => { void readFile(key, e.target.files?.[0], setText, setName); e.currentTarget.value = '' }} />
      <span className={s.fileTitle}>{label}</span><span className={s.fileMeta}>{t('adminConsole.importFileMeta')}</span>
      <span className={selectedName ? s.fileSelected : s.fileAction}>{selectedName ? <><CheckIcon size={12} />{selectedName}</> : t('adminConsole.importChooseFile')}</span>
    </label>
  )

  return (
    <Card id="import" title={t('adminConsole.import')}>
      <p className="muted small">{t('adminConsole.importHint')}</p>
      <div className={s.importFiles}>{tile('ideas', t('adminConsole.importIdeasFile'), ideasName, setIdeas, setIdeasName)}{tile('comments', t('adminConsole.importCommentsFile'), commentsName, setComments, setCommentsName)}</div>
      <div className={s.templateLinks}>
        <Button type="button" variant="ghost" size="sm" onClick={() => downloadFile('ideas-template.csv', IDEAS_TEMPLATE)}>{t('adminConsole.importIdeasTemplate')}</Button>
        <Button type="button" variant="ghost" size="sm" onClick={() => downloadFile('comments-template.csv', COMMENTS_TEMPLATE)}>{t('adminConsole.importCommentsTemplate')}</Button>
      </div>
      <div className={s.importActions}>
        <Button type="button" variant="secondary" loading={preview.isPending} disabled={!ideas.trim() || reading > 0 || run.isPending}
          onClick={() => { if (!ideas.trim()) { toast.error(t('adminConsole.importChooseIdeas')); return }; preview.mutate({ ideas, comments }, { onSuccess: setReport, onError: onErr }) }}>
          {t('adminConsole.importPreview')}
        </Button>
        <Button type="button" loading={run.isPending} disabled={!report || report.ideas === 0 || imported || reading > 0 || preview.isPending || run.isPending}
          onClick={() => run.mutate({ ideas, comments }, {
            onSuccess: (res) => { setReport(res); setImported(true); setIdeas(''); setComments(''); setIdeasName(''); setCommentsName(''); toast.info(t('adminConsole.importDone', { ideas: res.ideas, comments: res.comments })) },
            onError: onErr,
          })}>{t('adminConsole.importRun')}</Button>
      </div>
      {report && (
        <div className={`${s.importSummary} ${imported ? s.importSummaryDone : ''}`} role="status">
          {!imported && <p className={s.importReady}>{t('adminConsole.importReady', { ideas: report.ideas, comments: report.comments })}</p>}
          {report.skipped > 0 && <p className="muted small">{t('adminConsole.importSkipped', { n: report.skipped })}</p>}
          {statusesUsed.length > 0 && <p className="muted small">{t('adminConsole.importStatuses')}: {statusesUsed.map(([slug, n]) => `${labelFor(slug)} x ${n}`).join(', ')}</p>}
          {unknown.length > 0 && <p className="muted small">{t('adminConsole.importUnknown', { status: openStatus ? statusText(openStatus.name, openStatus.kind) : 'Open', names: unknown.map(([n, c]) => `${n} (${c})`).join(', ') })}</p>}
          {report.newCategories && report.newCategories.length > 0 && <p className="muted small">{t('adminConsole.importNewCategories', { names: report.newCategories.join(', ') })}</p>}
          {imported && (<><p>{t('adminConsole.importDone', { ideas: report.ideas, comments: report.comments })}</p>
            {(report.categoriesCreated ?? 0) + (report.usersCreated ?? 0) > 0 && <p className="muted small">{t('adminConsole.importCreated', { categories: report.categoriesCreated ?? 0, users: report.usersCreated ?? 0 })}</p>}</>)}
          {report.warnings?.length ? <><p className="small">{t('adminConsole.importWarnings')}</p><ul className={s.importWarnings}>{report.warnings.map((w, i) => <li key={`${i}-${w}`}>{w}</li>)}</ul></> : null}
          {report.errors?.length ? <><p className="small">{t('adminConsole.importErrors')}</p><ul className={s.importErrors}>{report.errors.map((e, i) => <li key={`${i}-${e}`}>{e}</li>)}</ul></> : null}
        </div>
      )}
    </Card>
  )
}

export async function copyText(value: string): Promise<void> {
  try { if (navigator.clipboard?.writeText) { await navigator.clipboard.writeText(value); return } } catch {}
  const area = Object.assign(document.createElement('textarea'), { value }); area.setAttribute('readonly', '')
  Object.assign(area.style, { position: 'fixed', top: '-9999px' }); document.body.appendChild(area); area.select()
  let copied = false; try { copied = document.execCommand('copy') } finally { area.remove() }
  if (!copied) throw new Error('copy_failed')
}

function CopySnippet({ value }: { value: string }) {
  const t = useT(), [copied, setCopied] = useState(false)
  useEffect(() => { if (!copied) return; const id = setTimeout(() => setCopied(false), 2000); return () => clearTimeout(id) }, [copied])
  return (
    <div className={s.snippetRow}>
      <pre className={s.snippet}>{value}</pre>
      <Button type="button" variant="secondary" size="sm" onClick={() => void copyText(value).then(() => { setCopied(true); toast.info(t('common.copied')) }).catch(() => toast.error(t('error.unknown')))}>
        {copied ? t('common.copied') : t('common.copy')}
      </Button>
    </div>
  )
}

function TeamCard({ users, settings, currentUserId }: { users: AdminUser[]; settings: AdminSettings; currentUserId: number }) {
  const t = useT(), setRole = useSetUserRole(), [confirmRemoveId, setConfirmRemoveId] = useState<number | null>(null)
  const [adding, setAdding] = useState(false), [query, setQuery] = useState('')
  const adminLimit = settings.adminLimit ?? 0, admins = users.filter((u) => u.isAdmin), members = users.filter((u) => !u.isAdmin)
  const match = query.trim().toLowerCase(), matches = match ? members.filter((u) => `${u.name} ${u.email}`.toLowerCase().includes(match)) : []
  const seatsFull = settings.plan === 'free' && adminLimit > 0 && admins.length >= adminLimit
  const updateRole = (id: number, isAdmin: boolean) => setRole.mutate({ id, isAdmin }, { onSuccess: () => { setConfirmRemoveId(null); setQuery(''); toast.info(t('adminConsole.roleUpdated')) }, onError: onErr })

  const renderUser = (u: AdminUser) => (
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
        {confirmRemoveId !== u.id && (
          <Button type="button" variant="ghost" size="sm" disabled={setRole.isPending || (!u.isAdmin && seatsFull)}
            title={!u.isAdmin && seatsFull ? t('adminConsole.seatsFull') : undefined}
            onClick={() => (u.isAdmin ? setConfirmRemoveId(u.id) : updateRole(u.id, true))}>
            {u.isAdmin ? t('adminConsole.removeAdmin') : t('adminConsole.makeAdmin')}
          </Button>
        )}
      </div>
      {confirmRemoveId === u.id && <ConfirmBar label={t('adminConsole.removeAdmin')} text={t('adminConsole.removeAdminConfirm', { name: u.name || u.email })}
        confirmText={t('adminConsole.yesRemoveAdmin')} cancelText={t('comment.cancel')} loading={setRole.isPending}
        onConfirm={() => updateRole(u.id, false)} onCancel={() => setConfirmRemoveId(null)} />}
    </div>
  )

  return (
    <Card id="team" title={t('adminConsole.team')}>
      <p className="muted small">{t('adminConsole.teamHint')}</p>
      {settings.plan === 'free' && adminLimit > 0 && (
        <div className={s.plan}>
          <div className={s.planRow}><span className={s.planName}>{t('adminConsole.freePlan')}</span><span className={s.planSeats}>{t('adminConsole.freeSeats', { used: admins.length, limit: adminLimit })}</span></div>
          <div className={s.planTrack} aria-hidden="true"><span className={s.planFill} style={{ width: `${Math.min(100, (admins.length / adminLimit) * 100)}%` }} /></div>
          {settings.upgradeUrl && <a href={settings.upgradeUrl} target="_blank" rel="noreferrer">{t('adminConsole.upgradeSeats')}</a>}
        </div>
      )}
      <div>{admins.map(renderUser)}</div>
      {members.length > 0 && (
        <div className={s.addAdmin}>
          <Button type="button" variant="secondary" size="sm" aria-expanded={adding} aria-controls="add-admin-panel" onClick={() => setAdding((o) => !o)}>{t('adminConsole.addAdmin')}</Button>
          {seatsFull && <p className="muted small">{t('adminConsole.seatsFullHint')}</p>}
          {adding && (
            <div id="add-admin-panel" className={s.addAdminPanel}>
              <Input label={t('adminConsole.findMember')} placeholder={t('adminConsole.memberSearchPlaceholder')} hint={t('adminConsole.memberSearchHint')} value={query} onChange={(e) => setQuery(e.target.value)} />
              {match && (matches.length > 0 ? <div>{matches.map(renderUser)}</div> : <p className="muted small">{t('adminConsole.noMemberMatch')}</p>)}
            </div>
          )}
        </div>
      )}
    </Card>
  )
}
