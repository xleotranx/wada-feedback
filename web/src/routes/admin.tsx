import { useSuspenseQuery } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { Link, Redirect } from 'wouter'
import {
  adminSettingsQuery,
  adminUsersQuery,
  meQuery,
  useCreateCategory,
  useDeleteCategory,
  useSetUserRole,
  useTestWebhook,
  useUpdateAdminSettings,
  useUpdateCategory,
} from '../api/queries'
import type { AdminSettings, AdminUser, Category } from '../api/types'
import { Button } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { Input } from '../components/Field'
import { ArrowLeftIcon } from '../components/Icons'
import { toast } from '../components/Toast'
import { useT } from '../i18n'
import { useDocumentTitle } from '../router'
import s from './admin.module.css'

export function AdminPage() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  useDocumentTitle(t('adminConsole.pageTitle'))

  if (!me.user) {
    return <Redirect to="/signin?redirect=/admin" replace />
  }
  if (!me.user.isAdmin) {
    return (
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
    )
  }

  return <AdminContent categories={me.site?.categories ?? []} currentUserId={me.user.id} />
}

function AdminContent({
  categories,
  currentUserId,
}: {
  categories: Category[]
  currentUserId: number
}) {
  const t = useT()
  const { data: settings } = useSuspenseQuery(adminSettingsQuery)
  const { data: users } = useSuspenseQuery(adminUsersQuery)

  return (
    <div className={s.page}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={14} />
        <span>{t('common.allIdeas')}</span>
      </Link>

      <header className="page-head">
        <h1>{t('adminConsole.pageTitle')}</h1>
        <p className="lead">{t('adminConsole.lead')}</p>
      </header>

      <div className={s.sections}>
        <SettingsForm key={JSON.stringify(settings)} initial={settings} />
        <CategoriesCard categories={categories} />
        <EmbedCard />
        <TeamCard users={users} currentUserId={currentUserId} />
      </div>
    </div>
  )
}

function SettingsForm({ initial }: { initial: AdminSettings }) {
  const t = useT()
  const [siteName, setSiteName] = useState(initial.siteName)
  const [heroTitle, setHeroTitle] = useState(initial.heroTitle)
  const [heroLead, setHeroLead] = useState(initial.heroLead)
  const [webhookUrl, setWebhookUrl] = useState(initial.webhookUrl)
  const [webhookSecret, setWebhookSecret] = useState('')
  const [notifyAdmins, setNotifyAdmins] = useState(initial.notifyAdminsNewPost)
  const [privateBoard, setPrivateBoard] = useState(initial.privateBoard)
  const [allowedDomains, setAllowedDomains] = useState(initial.allowedDomains)
  const [embedOrigins, setEmbedOrigins] = useState(initial.embedOrigins)

  const save = useUpdateAdminSettings()
  const testWh = useTestWebhook()

  const webhookDirty = webhookUrl !== initial.webhookUrl || webhookSecret.trim() !== ''
  const dirty =
    siteName !== initial.siteName ||
    heroTitle !== initial.heroTitle ||
    heroLead !== initial.heroLead ||
    webhookDirty ||
    notifyAdmins !== initial.notifyAdminsNewPost ||
    privateBoard !== initial.privateBoard ||
    allowedDomains !== initial.allowedDomains ||
    embedOrigins !== initial.embedOrigins

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    save.mutate(
      {
        siteName,
        heroTitle,
        heroLead,
        webhookUrl,
        ...(webhookSecret.trim() ? { webhookSecret: webhookSecret.trim() } : {}),
        notifyAdminsNewPost: notifyAdmins,
        privateBoard,
        allowedDomains,
        embedOrigins,
      },
      {
        onSuccess: () => {
          setWebhookSecret('')
          toast.info(t('adminConsole.saved'))
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  return (
    <form className={s.sections} onSubmit={onSubmit}>
      <section className={s.card}>
        <h2 className={s.sectionTitle}>{t('adminConsole.branding')}</h2>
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
      </section>

      <section className={s.card}>
        <h2 className={s.sectionTitle}>{t('adminConsole.notifications')}</h2>
        <label className={s.check}>
          <input
            type="checkbox"
            checked={notifyAdmins}
            onChange={(e) => setNotifyAdmins(e.target.checked)}
          />
          <span>
            <span>{t('adminConsole.notifyAdmins')}</span>
            <span className="muted small">{t('adminConsole.notifyAdminsHint')}</span>
          </span>
        </label>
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
          placeholder={initial.webhookSecretSet ? '••••••••' : ''}
          value={webhookSecret}
          onChange={(e) => setWebhookSecret(e.target.value)}
          hint={t('adminConsole.webhookSecretHint')}
        />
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
      </section>

      <section className={s.card}>
        <h2 className={s.sectionTitle}>{t('adminConsole.access')}</h2>
        <label className={s.check}>
          <input
            type="checkbox"
            checked={privateBoard}
            onChange={(e) => setPrivateBoard(e.target.checked)}
          />
          <span>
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
      </section>

      <div className={s.saveBar}>
        <span className="small muted" role="status">
          {save.error ? (
            <span className="error-text">{save.error.message}</span>
          ) : dirty ? (
            t('adminConsole.unsavedChanges')
          ) : null}
        </span>
        <Button type="submit" loading={save.isPending}>
          {t('common.saveChanges')}
        </Button>
      </div>
    </form>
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
    if (!newName.trim()) return
    create.mutate(newName, {
      onSuccess: () => {
        setNewName('')
        toast.info(t('adminConsole.categoryAdded'))
      },
      onError: (err) => toast.error(err.message),
    })
  }

  return (
    <section className={s.card}>
      <h2 className={s.sectionTitle}>{t('adminConsole.categories')}</h2>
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
        <input
          className="small"
          style={{ background: 'transparent', border: 'none', flex: 1, minWidth: 100 }}
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={40}
          aria-label={cat.name}
        />
        <span className={s.catSlug}>{cat.slug}</span>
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

function CopySnippet({ value }: { value: string }) {
  const t = useT()
  const [copied, setCopied] = useState(false)

  function onCopy() {
    void navigator.clipboard?.writeText(value).then(() => {
      setCopied(true)
      toast.info(t('common.copied'))
      setTimeout(() => setCopied(false), 2000)
    })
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

function EmbedCard() {
  const t = useT()
  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const snippet = `<script src="${origin}/widget.js" defer></script>`
  const directNew = `${origin}/new`

  return (
    <section className={s.card}>
      <h2 className={s.sectionTitle}>{t('adminConsole.embed')}</h2>
      <p className="muted small">{t('adminConsole.embedHint')}</p>
      <CopySnippet value={snippet} />
      <p className="muted small">{t('adminConsole.directLinkHint')}</p>
      <CopySnippet value={directNew} />
    </section>
  )
}

function TeamCard({ users, currentUserId }: { users: AdminUser[]; currentUserId: number }) {
  const t = useT()
  const setRole = useSetUserRole()
  const [confirmRemoveId, setConfirmRemoveId] = useState<number | null>(null)

  function updateRole(id: number, isAdmin: boolean) {
    setRole.mutate(
      { id, isAdmin },
      {
        onSuccess: () => {
          setConfirmRemoveId(null)
          toast.info(t('adminConsole.roleUpdated'))
        },
        onError: (err) => toast.error(err.message),
      },
    )
  }

  return (
    <section className={s.card}>
      <h2 className={s.sectionTitle}>{t('adminConsole.team')}</h2>
      <p className="muted small">{t('adminConsole.teamHint')}</p>
      <div>
        {users.map((u) => {
          const confirming = confirmRemoveId === u.id
          return (
            <div key={u.id} className={s.userBlock}>
              <div className={s.userRow}>
                <div className={s.userInfo}>
                  <div className={s.userName}>
                    {u.name} {u.id === currentUserId ? `(${t('adminConsole.you')})` : ''}
                  </div>
                  <div className={s.userEmail}>{u.email}</div>
                </div>
                {!confirming && (
                  <Button
                    type="button"
                    variant={u.isAdmin ? 'secondary' : 'ghost'}
                    size="sm"
                    disabled={setRole.isPending}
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
        })}
      </div>
    </section>
  )
}
