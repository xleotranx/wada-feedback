import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, Redirect, useLocation } from 'wouter'
import { ApiError } from '../api/client'
import { meQuery, similarQuery, useCreatePost, useRequestLink } from '../api/queries'
import type { Attachment, Me } from '../api/types'
import { Button } from '../components/Button'
import { fieldClass, Input, Textarea } from '../components/Field'
import { ArrowLeftIcon, ChevronDownIcon } from '../components/Icons'
import { ImagePicker, useImageUpload } from '../components/ImagePicker'
import { StatusBadge } from '../components/StatusBadge'
import { postParam } from '../components/text'
import { toast } from '../components/Toast'
import { VoteButton } from '../components/VoteButton'
import { clearDraft, DRAFT_KEY, draftKey, loadDraft, saveDraft } from '../draft'
import { getLang, useT } from '../i18n'
import { buildUrl, getReturnLink, useDocumentTitle, useSearchParams } from '../router'
import { useUnsavedChanges } from '../useUnsavedChanges'
import s from './new.module.css'

export function NewIdea() {
  const { data: me } = useSuspenseQuery(meQuery)
  if (me.site?.privateBoard && !me.user) return <Redirect to={buildUrl('/signin', { redirect: '/new', intent: 'idea' })} replace />
  return <IdeaForm key={draftKey(me.user?.id)} me={me} />
}

function IdeaForm({ me }: { me: Me }) {
  const t = useT()
  const [, navigate] = useLocation()
  const create = useCreatePost()
  const requestLink = useRequestLink()
  const key = draftKey(me.user?.id)
  const params = useSearchParams()
  const categories = me.site?.categories ?? []
  const back = getReturnLink()

  const [initial] = useState(() => {
    const guest = me.user && params.resume === '1' ? loadDraft(DRAFT_KEY) : null
    const draft = guest ?? loadDraft(key)
    const category = categories.find((cat) => String(cat.id) === draft?.categoryId)
    return {
      draft,
      categoryId: category ? String(category.id) : '',
      fromGuest: Boolean(guest),
    }
  })
  const [title, setTitle] = useState(initial.draft?.title ?? '')
  const [body, setBody] = useState(initial.draft?.body ?? '')
  const [categoryId, setCategoryId] = useState(initial.categoryId)
  const [restored, setRestored] = useState(Boolean(initial.draft))
  const [unsaved, setUnsaved] = useState(false)
  const [unconfirmed, setUnconfirmed] = useState(Boolean(initial.draft?.submissionId))
  const [confirmDiscard, setConfirmDiscard] = useState(false)
  const [email, setEmail] = useState('')
  const [onBehalfEmail, setOnBehalfEmail] = useState('')
  const [onBehalfName, setOnBehalfName] = useState('')
  const [attachments, setAttachments] = useState<Attachment[]>(initial.draft?.attachments ?? [])
  const [debounced, setDebounced] = useState('')
  const imageUpload = useImageUpload(attachments, setAttachments, 3)
  const submissionId = useRef(initial.draft?.submissionId)
  const moveGuestDraft = useRef(initial.fromGuest)
  const extrasRef = useRef<HTMLDetailsElement>(null)
  const busy = create.isPending || requestLink.isPending

  useDocumentTitle(t('new.pageTitle'))
  useUnsavedChanges(unsaved || imageUpload.uploading > 0 || imageUpload.failed.length > 0 || Boolean(onBehalfEmail || onBehalfName), t('common.unsavedLeave'))

  useEffect(() => {
    const saved = saveDraft(key, { title, body, categoryId, attachments, submissionId: submissionId.current })
    setUnsaved(!saved && Boolean(title || body || categoryId || attachments.length))
    if (saved && moveGuestDraft.current) {
      clearDraft(DRAFT_KEY)
      moveGuestDraft.current = false
    }
  }, [key, title, body, categoryId, attachments])
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(title.trim()), 250)
    return () => clearTimeout(timer)
  }, [title])
  useEffect(() => {
    if (categoryId && !categories.some((cat) => String(cat.id) === categoryId)) setCategoryId('')
  }, [categoryId, categories])
  useEffect(() => {
    if (extrasRef.current && (initial.categoryId || attachments.length > 0 || imageUpload.failed.length > 0)) extrasRef.current.open = true
  }, [initial.categoryId, attachments.length, imageUpload.failed.length])

  const { data: similar = [] } = useQuery(similarQuery(debounced))
  const extrasLabel = !me.user ? 'new.topic' : categories.length > 0 ? 'new.topicAndImages' : 'new.images'
  const blockedByImages = imageUpload.uploading > 0 || imageUpload.failed.length > 0

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (busy || title.trim().length < 5 || blockedByImages) return
    if (!me.user) {
      if (!saveDraft(key, { title, body, categoryId })) {
        setUnsaved(true)
        return
      }
      setUnsaved(false)
      requestLink.mutate({ email, redirect: '/new?resume=1', lang: getLang() },
        { onSuccess: () => navigate(buildUrl('/signin/check', { email, redirect: '/new?resume=1', intent: 'idea' })) })
      return
    }
    const id = submissionId.current ??= Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, '0')).join('')
    setUnsaved(!saveDraft(key, { title, body, categoryId, attachments, submissionId: id }))
    create.mutate({
      title, body, categoryId: categoryId ? Number(categoryId) : null, attachmentIds: attachments.map((a) => a.id), submissionId: id,
      ...(onBehalfEmail.trim() ? { onBehalfOfEmail: onBehalfEmail.trim(), onBehalfOfName: onBehalfName.trim() } : {}),
    }, {
      onSuccess: (post) => {
        clearDraft(key)
        toast.info(t('new.posted'))
        navigate(`/p/${postParam(post)}`, { replace: true })
      },
      onError: (error) => {
        if (!(error instanceof ApiError) || error.status === 0 || error.status >= 500 || error.code === 'invalid_response') setUnconfirmed(true)
      },
    })
  }

  return (
    <div className={s.wrap}>
      <Link href={back.href} className="back"><ArrowLeftIcon size={15} /><span>{back.label}</span></Link>
      <header className="page-head"><h1>{t('new.pageTitle')}</h1></header>
      <form className={s.formCard} onSubmit={onSubmit} onPaste={me.user && !busy ? imageUpload.onPaste : undefined}>
        <fieldset className={s.fields} disabled={busy}>
          {restored && (
            <div className={s.draftBanner}>
              <span role="status">{t(confirmDiscard ? 'new.discardConfirm' : 'new.draftRestored')}</span>
              {confirmDiscard ? (
                <div className="row">
                  <Button variant="danger" size="sm" disabled={imageUpload.uploading > 0} onClick={() => {
                    clearDraft(key)
                    submissionId.current = undefined
                    setUnconfirmed(false)
                    create.reset()
                    setTitle('')
                    setBody('')
                    setCategoryId('')
                    setAttachments([])
                    imageUpload.clearFailures()
                    setOnBehalfEmail('')
                    setOnBehalfName('')
                    setRestored(false)
                    setConfirmDiscard(false)
                  }}>{t('new.discardDraft')}</Button>
                  <Button variant="ghost" size="sm" onClick={() => setConfirmDiscard(false)}>{t('common.cancel')}</Button>
                </div>
              ) : (
                <Button variant="ghost" size="sm" onClick={() => setConfirmDiscard(true)}>{t('new.discardDraft')}</Button>
              )}
            </div>
          )}
          <Input label={t('new.titleLabel')} placeholder={t('new.titlePlaceholder')}
            hint={title.trim() && title.trim().length < 5 ? t('new.titleMin') : undefined}
            value={title} onChange={(e) => setTitle(e.target.value)} minLength={5} maxLength={120} counter required
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                e.preventDefault()
                e.currentTarget.form?.querySelector('textarea')?.focus()
              }
            }} />
          <Textarea label={t('new.bodyLabel')} placeholder={t('new.bodyPlaceholder')}
            value={body} onChange={(e) => setBody(e.target.value)} maxLength={5000} counter className={s.description} />
          {similar.length > 0 && (
            <aside className={s.similar} aria-label={t('new.similarAria')}>
              <p className={s.similarHeading}>{t('new.similarNote')}</p>
              <ul className={s.list}>
                {similar.slice(0, 3).map((post) => (
                  <li key={post.id} className={s.item}>
                    {me.user && <VoteButton post={post} size="sm" />}
                    <Link href={`/p/${postParam(post)}`} className={s.itemLink}>{post.title}</Link>
                    <StatusBadge status={post.status} name={post.statusName} kind={post.statusKind} />
                  </li>
                ))}
              </ul>
            </aside>
          )}
          {(me.user || categories.length > 0) && <details className={s.extras} ref={extrasRef}>
            <summary><ChevronDownIcon size={16} />{t(extrasLabel)}</summary>
            <div className="stack">
              {categories.length > 0 && (
                <div>
                  <label className={`small muted ${s.label}`} htmlFor="new-category">{t('new.categoryLabel')}</label>
                  <select id="new-category" className={fieldClass} value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
                    <option value="">{t('new.categoryNone')}</option>
                    {categories.map((cat) => <option key={cat.id} value={String(cat.id)}>{cat.name}</option>)}
                  </select>
              </div>
              )}
              {me.user && <>
                {/* A saved draft can still be open in another tab after its screenshots have been posted. */}
                <ImagePicker upload={imageUpload} items={attachments} max={3} compact deferDelete />
                {attachments.length > 0 && <p className="small muted">{t('new.draftImages')}</p>}
              </>}
            </div>
          </details>}
          {me.user?.isAdmin && (
            <details className={s.extras}>
              <summary><ChevronDownIcon size={16} />{t('new.onBehalfSummary')}</summary>
              <div className="stack">
                <Input label={t('new.onBehalfEmail')} type="email" placeholder="customer@example.com" value={onBehalfEmail} onChange={(e) => setOnBehalfEmail(e.target.value)} />
                <Input label={t('new.onBehalfName')} placeholder={t('settings.namePlaceholder')} value={onBehalfName} onChange={(e) => setOnBehalfName(e.target.value)} maxLength={50} />
              </div>
            </details>
          )}
          {unsaved && <p className="error-text" role="alert">{t(me.user ? 'new.draftUnsaved' : 'new.guestDraftUnsaved')}</p>}
          {me.user ? (
            <>
              {unconfirmed && <p className="error-text" role="alert">{t('new.postUnconfirmed')}</p>}
              {create.error && (!unconfirmed || (create.error instanceof ApiError && create.error.status >= 400 && create.error.status < 500)) &&
                <p className="error-text" role="alert">{create.error.message}</p>}
              <div className={s.actions}>
                <Button type="submit" loading={create.isPending} disabled={title.trim().length < 5 || blockedByImages}>
                  {t(imageUpload.uploading > 0 ? 'images.uploading' : unconfirmed ? 'new.retryPost' : 'new.submit')}
                </Button>
              </div>
            </>
          ) : (
            <div className={s.guestBox}>
              <Input label={t('signin.emailLabel')} type="email" autoComplete="email" placeholder={t('signin.emailPlaceholder')}
                hint={t('new.guestSignInLead')} value={email} onChange={(e) => setEmail(e.target.value)} error={requestLink.error?.message} required />
              <div className={s.actions}>
                <Button type="submit" loading={requestLink.isPending} disabled={title.trim().length < 5 || !email.trim()}>{t('new.guestSubmit')}</Button>
              </div>
            </div>
          )}
        </fieldset>
      </form>
    </div>
  )
}
