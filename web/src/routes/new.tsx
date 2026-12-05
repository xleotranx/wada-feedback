import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useState, type FormEvent } from 'react'
import { Link, Redirect, useLocation } from 'wouter'
import { meQuery, similarQuery, useCreatePost, useRequestLink } from '../api/queries'
import type { Attachment } from '../api/types'
import { Button } from '../components/Button'
import { fieldClass, Input, Textarea } from '../components/Field'
import { ArrowLeftIcon, ChevronUpIcon, SparkleIcon } from '../components/Icons'
import { ImagePicker, useImageUpload } from '../components/ImagePicker'
import { StatusBadge } from '../components/StatusBadge'
import { postParam } from '../components/text'
import { getLang, useT } from '../i18n'
import { buildUrl, useDocumentTitle } from '../router'
import s from './new.module.css'

const DRAFT_KEY = 'wada_new_draft'

interface Draft {
  title: string
  body: string
  categoryId: string
}

function loadDraft(): Draft | null {
  try {
    const raw = localStorage.getItem(DRAFT_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<Draft>
    if (typeof parsed.title !== 'string' && typeof parsed.body !== 'string') return null
    const title = typeof parsed.title === 'string' ? parsed.title : ''
    const body = typeof parsed.body === 'string' ? parsed.body : ''
    const categoryId = typeof parsed.categoryId === 'string' ? parsed.categoryId : ''
    if (!title && !body && !categoryId) return null
    return { title, body, categoryId }
  } catch {
    return null
  }
}

function saveDraft(draft: Draft) {
  try {
    if (!draft.title && !draft.body && !draft.categoryId) {
      localStorage.removeItem(DRAFT_KEY)
      return
    }
    localStorage.setItem(DRAFT_KEY, JSON.stringify(draft))
  } catch {
    // ignore storage errors
  }
}

function clearDraft() {
  try {
    localStorage.removeItem(DRAFT_KEY)
  } catch {
    // ignore storage errors
  }
}

export function NewIdea() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  const [, navigate] = useLocation()
  const create = useCreatePost()
  const requestLink = useRequestLink()

  const initialDraft = loadDraft()
  const [title, setTitle] = useState(initialDraft?.title ?? '')
  const [body, setBody] = useState(initialDraft?.body ?? '')
  const [categoryId, setCategoryId] = useState(initialDraft?.categoryId ?? '')
  const [restored, setRestored] = useState(Boolean(me.user && initialDraft))
  const [email, setEmail] = useState('')
  const [onBehalfEmail, setOnBehalfEmail] = useState('')
  const [onBehalfName, setOnBehalfName] = useState('')
  const [attachments, setAttachments] = useState<Attachment[]>([])
  const [debounced, setDebounced] = useState('')
  const { onPaste: onPasteImages } = useImageUpload(attachments, setAttachments, 3)
  const categories = me.site?.categories ?? []

  useEffect(() => {
    saveDraft({ title, body, categoryId })
  }, [title, body, categoryId])

  useEffect(() => {
    const timer = setTimeout(() => setDebounced(title.trim()), 300)
    return () => clearTimeout(timer)
  }, [title])

  const { data: similar = [] } = useQuery(similarQuery(debounced))
  useDocumentTitle(t('new.pageTitle'))

  if (me.site?.privateBoard && !me.user) {
    return <Redirect to={buildUrl('/signin', { redirect: '/new', intent: 'idea' })} replace />
  }

  function discardDraft() {
    clearDraft()
    setTitle('')
    setBody('')
    setCategoryId('')
    setRestored(false)
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (!me.user) {
      saveDraft({ title, body, categoryId })
      requestLink.mutate(
        { email, redirect: '/new?resume=1', lang: getLang() },
        { onSuccess: () => navigate(buildUrl('/signin/check', { email })) },
      )
      return
    }
    create.mutate(
      {
        title,
        body,
        categoryId: categoryId ? Number(categoryId) : null,
        attachmentIds: attachments.map((a) => a.id),
        ...(onBehalfEmail.trim()
          ? { onBehalfOfEmail: onBehalfEmail.trim(), onBehalfOfName: onBehalfName.trim() }
          : {}),
      },
      {
        onSuccess: (p) => {
          clearDraft()
          navigate(`/p/${postParam(p)}`)
        },
      },
    )
  }

  return (
    <div className={s.wrap}>
      <Link href="/" className="back">
        <ArrowLeftIcon size={15} />
        <span>{t('common.allIdeas')}</span>
      </Link>

      <header className="page-head">
        <h1>{t('new.pageTitle')}</h1>
        <p className="lead">{t('new.lead')}</p>
      </header>

      <form
        className={`stack ${s.formCard}`}
        onSubmit={onSubmit}
        onPaste={me.user ? onPasteImages : undefined}
      >
        {restored && (
          <div className={s.draftBanner} role="status">
            <span>{t('new.draftRestored')}</span>
            <Button type="button" variant="ghost" size="sm" onClick={discardDraft}>
              {t('new.discardDraft')}
            </Button>
          </div>
        )}

        <Input
          label={t('new.titleLabel')}
          placeholder={t('new.titlePlaceholder')}
          hint={
            title.trim() && title.trim().length < 5 ? t('new.titleMin') : t('new.titleHint')
          }
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          minLength={5}
          maxLength={120}
          counter
          required
          autoFocus
        />

        {similar.length > 0 && (
          <aside className={s.similar} aria-label={t('new.similarAria')}>
            <p className={s.heading}>
              <SparkleIcon size={14} className={s.headingIcon} />
              <span>{t('new.similarNote')}</span>
            </p>
            <ul className={s.list}>
              {similar.map((p) => (
                <li key={p.id} className={s.item}>
                  <div className={s.itemMain}>
                    <span className={s.votes}>
                      <ChevronUpIcon size={12} />
                      <span>{p.votes}</span>
                    </span>
                    <Link href={`/p/${postParam(p)}`} className={s.itemLink}>
                      {p.title}
                    </Link>
                  </div>
                  <StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} />
                </li>
              ))}
            </ul>
          </aside>
        )}

        {categories.length > 0 && (
          <div>
            <label className="small muted" htmlFor="new-category" style={{ display: 'block', marginBottom: 6 }}>
              {t('new.categoryLabel')}
            </label>
            <select
              id="new-category"
              className={fieldClass}
              value={categoryId}
              onChange={(e) => setCategoryId(e.target.value)}
            >
              <option value="">{t('new.categoryNone')}</option>
              {categories.map((c) => (
                <option key={c.id} value={String(c.id)}>
                  {c.name}
                </option>
              ))}
            </select>
          </div>
        )}

        <Textarea
          label={t('new.bodyLabel')}
          placeholder={t('new.bodyPlaceholder')}
          hint={t('new.bodyHint')}
          value={body}
          onChange={(e) => setBody(e.target.value)}
          maxLength={5000}
          counter
        />

        {me.user ? (
          <ImagePicker items={attachments} onChange={setAttachments} max={3} />
        ) : (
          <p className="muted small">{t('new.imagesNeedSignIn')}</p>
        )}

        {me.user ? (
          <>
            {me.user.isAdmin && (
              <details className={s.similar}>
                <summary className="small muted" style={{ cursor: 'pointer', fontWeight: 500 }}>
                  {t('new.onBehalfSummary')}
                </summary>
                <div className="stack" style={{ marginTop: 12 }}>
                  <Input
                    label={t('new.onBehalfEmail')}
                    type="email"
                    placeholder="customer@example.com"
                    value={onBehalfEmail}
                    onChange={(e) => setOnBehalfEmail(e.target.value)}
                  />
                  <Input
                    label={t('new.onBehalfName')}
                    placeholder={t('settings.namePlaceholder')}
                    value={onBehalfName}
                    onChange={(e) => setOnBehalfName(e.target.value)}
                    maxLength={50}
                  />
                </div>
              </details>
            )}
            {create.error && (
              <p className="error-text" role="alert">
                {create.error.message}
              </p>
            )}
            <div className={s.actions}>
              <Button type="submit" loading={create.isPending} disabled={title.trim().length < 5}>
                {t('new.submit')}
              </Button>
            </div>
          </>
        ) : (
          <div className={s.guestBox}>
            <p className="small muted">{t('new.guestSignInLead')}</p>
            <Input
              label={t('signin.emailLabel')}
              type="email"
              autoComplete="email"
              placeholder={t('signin.emailPlaceholder')}
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              error={requestLink.error?.message}
              required
            />
            <div className={s.actions}>
              <Button
                type="submit"
                loading={requestLink.isPending}
                disabled={title.trim().length < 5 || !email.trim()}
              >
                {t('new.guestSubmit')}
              </Button>
            </div>
          </div>
        )}
      </form>
    </div>
  )
}
