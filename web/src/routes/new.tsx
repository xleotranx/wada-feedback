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
import { buildUrl, useDocumentTitle, useSearchParams } from '../router'
import s from './new.module.css'

const DRAFT_KEY = 'wada_new_draft'
const draftKey = (userID?: number) => (userID ? `${DRAFT_KEY}:${userID}` : DRAFT_KEY)
interface Draft { title: string; body: string; categoryId: string }

function loadDraft(key: string): Draft | null {
  try {
    const raw = localStorage.getItem(key)
    if (!raw) return null
    const p = JSON.parse(raw) as Partial<Draft>
    if (typeof p.title !== 'string' && typeof p.body !== 'string') return null
    const title = typeof p.title === 'string' ? p.title : '', body = typeof p.body === 'string' ? p.body : '', categoryId = typeof p.categoryId === 'string' ? p.categoryId : ''
    return title || body || categoryId ? { title, body, categoryId } : null
  } catch { return null }
}
function saveDraft(key: string, d: Draft) {
  try { !d.title && !d.body && !d.categoryId ? localStorage.removeItem(key) : localStorage.setItem(key, JSON.stringify(d)) } catch {}
}
const clearDraft = (key: string) => { try { localStorage.removeItem(key) } catch {} }

export function NewIdea() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  const [, navigate] = useLocation()
  const create = useCreatePost(), requestLink = useRequestLink()
  const key = draftKey(me.user?.id), params = useSearchParams()
  const [initialDraft] = useState(() => {
    const own = loadDraft(key)
    if (own || !me.user || params.resume !== '1') return own
    const guest = loadDraft(DRAFT_KEY)
    if (guest) clearDraft(DRAFT_KEY)
    return guest
  })
  const [title, setTitle] = useState(initialDraft?.title ?? ''), [body, setBody] = useState(initialDraft?.body ?? ''), [categoryId, setCategoryId] = useState(initialDraft?.categoryId ?? '')
  const [restored, setRestored] = useState(Boolean(me.user && initialDraft))
  const [email, setEmail] = useState(''), [onBehalfEmail, setOnBehalfEmail] = useState(''), [onBehalfName, setOnBehalfName] = useState('')
  const [attachments, setAttachments] = useState<Attachment[]>([]), [debounced, setDebounced] = useState('')
  const imageUpload = useImageUpload(attachments, setAttachments, 3)
  const categories = me.site?.categories ?? []

  useEffect(() => saveDraft(key, { title, body, categoryId }), [title, body, categoryId])
  useEffect(() => { const id = setTimeout(() => setDebounced(title.trim()), 300); return () => clearTimeout(id) }, [title])
  useEffect(() => { if (categoryId && !categories.some((c) => String(c.id) === categoryId)) setCategoryId('') }, [categories, categoryId])

  const { data: similar = [] } = useQuery(similarQuery(debounced))
  useDocumentTitle(t('new.pageTitle'))

  if (me.site?.privateBoard && !me.user) return <Redirect to={buildUrl('/signin', { redirect: '/new', intent: 'idea' })} replace />

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (create.isPending || requestLink.isPending || imageUpload.uploading > 0) return
    if (!me.user) {
      saveDraft(key, { title, body, categoryId })
      requestLink.mutate({ email, redirect: '/new?resume=1', lang: getLang() },
        { onSuccess: () => navigate(buildUrl('/signin/check', { email, redirect: '/new?resume=1', intent: 'idea' })) })
      return
    }
    create.mutate({
      title, body, categoryId: categoryId ? Number(categoryId) : null, attachmentIds: attachments.map((a) => a.id),
      ...(onBehalfEmail.trim() ? { onBehalfOfEmail: onBehalfEmail.trim(), onBehalfOfName: onBehalfName.trim() } : {}),
    }, { onSuccess: (p) => { clearDraft(key); navigate(`/p/${postParam(p)}`) } })
  }

  return (
    <div className={s.wrap}>
      <Link href="/" className="back"><ArrowLeftIcon size={15} /><span>{t('common.allIdeas')}</span></Link>
      <header className="page-head"><h1>{t('new.pageTitle')}</h1><p className="lead">{t('new.lead')}</p></header>
      <form className={`stack ${s.formCard}`} onSubmit={onSubmit} onPaste={me.user ? imageUpload.onPaste : undefined}>
        {restored && (
          <div className={s.draftBanner} role="status">
            <span>{t('new.draftRestored')}</span>
            <Button type="button" variant="ghost" size="sm" onClick={() => {
              if (typeof window.confirm === 'function' && !window.confirm(t('new.discardConfirm'))) return
              clearDraft(key); setTitle(''); setBody(''); setCategoryId(''); setRestored(false)
            }}>
              {t('new.discardDraft')}
            </Button>
          </div>
        )}
        <Input label={t('new.titleLabel')} placeholder={t('new.titlePlaceholder')}
          hint={title.trim() && title.trim().length < 5 ? t('new.titleMin') : t('new.titleHint')}
          value={title} onChange={(e) => setTitle(e.target.value)} minLength={5} maxLength={120} counter required autoFocus
          onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); e.currentTarget.form?.querySelector('textarea')?.focus() } }} />
        {similar.length > 0 && (
          <aside className={s.similar} aria-label={t('new.similarAria')}>
            <p className={s.heading}><SparkleIcon size={14} className={s.headingIcon} /><span>{t('new.similarNote')}</span></p>
            <ul className={s.list}>
              {similar.map((p) => (
                <li key={p.id} className={s.item}>
                  <div className={s.itemMain}>
                    <span className={s.votes}><ChevronUpIcon size={12} /><span>{p.votes}</span></span>
                    <Link href={`/p/${postParam(p)}`} className={s.itemLink}>{p.title}</Link>
                  </div>
                  <StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} />
                </li>
              ))}
            </ul>
          </aside>
        )}
        {categories.length > 0 && (
          <div>
            <label className={`small muted ${s.label}`} htmlFor="new-category">{t('new.categoryLabel')}</label>
            <select id="new-category" className={fieldClass} value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
              <option value="">{t('new.categoryNone')}</option>
              {categories.map((c) => <option key={c.id} value={String(c.id)}>{c.name}</option>)}
            </select>
          </div>
        )}
        <Textarea label={t('new.bodyLabel')} placeholder={t('new.bodyPlaceholder')} hint={t('new.bodyHint')}
          value={body} onChange={(e) => setBody(e.target.value)} maxLength={5000} counter />
        {me.user ? <ImagePicker upload={imageUpload} items={attachments} max={3} /> : <p className="muted small">{t('new.imagesNeedSignIn')}</p>}
        {me.user ? (
          <>
            {me.user.isAdmin && (
              <details className={s.similar}>
                <summary className="small muted" style={{ cursor: 'pointer', fontWeight: 500 }}>{t('new.onBehalfSummary')}</summary>
                <div className="stack" style={{ marginTop: 12 }}>
                  <Input label={t('new.onBehalfEmail')} type="email" placeholder="customer@example.com" value={onBehalfEmail} onChange={(e) => setOnBehalfEmail(e.target.value)} />
                  <Input label={t('new.onBehalfName')} placeholder={t('settings.namePlaceholder')} value={onBehalfName} onChange={(e) => setOnBehalfName(e.target.value)} maxLength={50} />
                </div>
              </details>
            )}
            {create.error && <p className="error-text" role="alert">{create.error.message}</p>}
            <div className={s.actions}>
              <Button type="submit" loading={create.isPending} disabled={title.trim().length < 5 || imageUpload.uploading > 0}>
                {t(imageUpload.uploading > 0 ? 'images.uploading' : 'new.submit')}
              </Button>
            </div>
          </>
        ) : (
          <div className={s.guestBox}>
            <p className="small muted">{t('new.guestSignInLead')}</p>
            <Input label={t('signin.emailLabel')} type="email" autoComplete="email" placeholder={t('signin.emailPlaceholder')}
              value={email} onChange={(e) => setEmail(e.target.value)} error={requestLink.error?.message} required />
            <div className={s.actions}>
              <Button type="submit" loading={requestLink.isPending} disabled={title.trim().length < 5 || !email.trim()}>{t('new.guestSubmit')}</Button>
            </div>
          </div>
        )}
      </form>
    </div>
  )
}
