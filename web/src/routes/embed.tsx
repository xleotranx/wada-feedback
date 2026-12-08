import { useSuspenseInfiniteQuery, useSuspenseQuery } from '@tanstack/react-query'
import { Suspense, useEffect, useRef, useState, type FormEvent } from 'react'
import { Link } from 'wouter'
import { changelogQuery, meQuery, postsQuery, useCreatePost } from '../api/queries'
import { Button } from '../components/Button'
import { fieldClass, Input, Textarea } from '../components/Field'
import { ImageGallery } from '../components/ImageGallery'
import { Markdown } from '../components/Markdown'
import { PendingVote } from '../components/PendingVote'
import { PostRow } from '../components/PostRow'
import { formatDate, postParam } from '../components/text'
import { toast } from '../components/Toast'
import { openEmbedSignIn } from '../embedAuth'
import { useT } from '../i18n'
import { useDocumentTitle, useSearchParams } from '../router'
import s from './embed.module.css'

type EmbedTab = 'top' | 'changelog' | 'new'
const EMBED_DRAFT_KEY = 'wada_embed_draft'
interface EmbedDraft { title: string; body: string; categoryId: string; submit?: boolean }

function loadEmbedDraft(): EmbedDraft | null {
  try {
    const raw = sessionStorage.getItem(EMBED_DRAFT_KEY)
    if (!raw) return null
    const p = JSON.parse(raw) as Partial<EmbedDraft>
    return typeof p.title === 'string' ? { title: p.title, body: typeof p.body === 'string' ? p.body : '', categoryId: typeof p.categoryId === 'string' ? p.categoryId : '', submit: Boolean(p.submit) } : null
  } catch { return null }
}
function saveEmbedDraft(d: EmbedDraft | null) {
  try {
    if (!d || (!d.title && !d.body && !d.categoryId && !d.submit)) sessionStorage.removeItem(EMBED_DRAFT_KEY)
    else sessionStorage.setItem(EMBED_DRAFT_KEY, JSON.stringify(d))
  } catch {}
}

export function EmbedPage() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  const params = useSearchParams()
  const [tab, setTab] = useState<EmbedTab>(() => {
    if (loadEmbedDraft()?.submit) return 'new'
    return params.tab === 'new' || params.tab === 'changelog' ? params.tab : 'top'
  })
  useDocumentTitle(me.siteName || 'Feedback')

  useEffect(() => {
    let target = '*'
    try { target = new URL(document.referrer).origin } catch {}
    const send = () => window.parent?.postMessage({ type: 'wada-feedback:height', height: Math.ceil(document.body.scrollHeight) }, target)
    send()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(send)
    ro.observe(document.body)
    return () => ro.disconnect()
  }, [tab])

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => { if (e.key === 'Escape') window.parent?.postMessage({ type: 'wada-feedback:close' }, '*') }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  if (me.site?.privateBoard && !me.user) {
    return (
      <div className={s.wrap}>
        <header className={s.head}><h1 className={s.brand}>{me.siteName || 'Feedback'}</h1></header>
        <div className={s.formCard}><p className="small muted">{t('embed.privateLead')}</p><Button onClick={openEmbedSignIn}>{t('common.signIn')}</Button></div>
      </div>
    )
  }

  return (
    <div className={s.wrap}>
      <header className={s.head}>
        <h1 className={s.brand}>{me.siteName || 'Feedback'}</h1>
        {!me.user && <Button variant="ghost" size="sm" onClick={openEmbedSignIn}>{t('common.signIn')}</Button>}
        <a href="/" target="_blank" rel="noopener noreferrer" className={s.extLink}>{t('embed.openBoard')}</a>
      </header>
      <div className={s.tabs} role="group" aria-label={t('embed.tabsAria')}>
        {([['top', 'embed.topIdeas'], ['changelog', 'common.changelog'], ['new', 'board.shareIdea']] as const).map(([key, label]) => (
          <button key={key} type="button" aria-pressed={tab === key} className={`${s.tab} ${tab === key ? s.tabActive : ''}`}
            onClick={() => setTab(key)}>{t(label)}</button>
        ))}
      </div>
      <Suspense fallback={<p className="muted small" role="status">{t('common.loading')}</p>}>
        {tab === 'top' ? <EmbedTopList /> : tab === 'changelog' ? <EmbedChangelog /> : <EmbedForm onCreated={() => setTab('top')} />}
      </Suspense>
      <PendingVote />
    </div>
  )
}

function EmbedTopList() {
  const t = useT()
  const { data } = useSuspenseInfiniteQuery(postsQuery({ sort: 'top' }))
  const posts = data.pages.flatMap((p) => p.posts).slice(0, 10)
  return posts.length === 0 ? <p className="muted small">{t('board.emptyTitle')}</p> : <div className={s.listCard}>{posts.map((p) => <PostRow key={p.id} post={p} />)}</div>
}

function EmbedChangelog() {
  const t = useT()
  const { data } = useSuspenseQuery(changelogQuery)
  if (data.posts.length === 0) return <p className="muted small">{t('changelog.emptyTitle')}</p>
  return (
    <div className={s.listCard}>
      {data.posts.slice(0, 5).map((p) => (
        <article key={p.id} className={s.changelogItem}>
          <div className={s.changelogTop}>
            <Link href={`/p/${postParam(p)}`} className={s.changelogTitle}>{p.title}</Link>
            {p.changelogPublishedAt && <time className={s.changelogDate} dateTime={p.changelogPublishedAt}>{formatDate(p.changelogPublishedAt)}</time>}
          </div>
          {p.response && <div className={`${s.changelogResponse} small`}><Markdown text={p.response} /></div>}
          <ImageGallery attachments={p.attachments} />
        </article>
      ))}
    </div>
  )
}

function EmbedForm({ onCreated }: { onCreated: () => void }) {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  const categories = me.site?.categories ?? []
  const [initial] = useState(() => loadEmbedDraft())
  const [title, setTitle] = useState(initial?.title ?? ''), [body, setBody] = useState(initial?.body ?? ''), [categoryId, setCategoryId] = useState(initial?.categoryId ?? '')
  const create = useCreatePost()
  const pendingSubmit = useRef(Boolean(initial?.submit))
  const autoSubmitted = useRef(false)

  useEffect(() => {
    if (!me.user) saveEmbedDraft({ title, body, categoryId, submit: pendingSubmit.current })
  }, [me.user, title, body, categoryId])

  useEffect(() => {
    if (autoSubmitted.current || !me.user) return
    autoSubmitted.current = true
    const draft = loadEmbedDraft()
    const shouldSubmit = pendingSubmit.current || Boolean(draft?.submit)
    const submitTitle = draft?.title ?? title
    const submitBody = draft?.body ?? body
    const submitCategory = draft?.categoryId ?? categoryId
    if (!shouldSubmit || submitTitle.trim().length < 5) return
    pendingSubmit.current = false
    const validCat = categories.some((c) => String(c.id) === submitCategory) ? Number(submitCategory) : null
    saveEmbedDraft(null)
    create.mutate({ title: submitTitle, body: submitBody, categoryId: validCat }, {
      onSuccess: () => { toast.info(t('embed.posted')); setTitle(''); setBody(''); setCategoryId(''); onCreated() },
    })
  }, [me.user, title, body, categoryId, categories, create, onCreated, t])

  return (
    <form className={`stack ${s.formCard}`} onSubmit={(e: FormEvent) => {
      e.preventDefault()
      if (!me.user) {
        pendingSubmit.current = title.trim().length >= 5
        saveEmbedDraft({ title, body, categoryId, submit: pendingSubmit.current })
        openEmbedSignIn()
        return
      }
      if (create.isPending || title.trim().length < 5) return
      const validCat = categories.some((c) => String(c.id) === categoryId) ? Number(categoryId) : null
      saveEmbedDraft(null)
      create.mutate({ title, body, categoryId: validCat }, {
        onSuccess: () => { toast.info(t('embed.posted')); setTitle(''); setBody(''); setCategoryId(''); onCreated() },
      })
    }}>
      <Input label={t('new.titleLabel')} placeholder={t('new.titlePlaceholder')} value={title} onChange={(e) => setTitle(e.target.value)} minLength={5} maxLength={120} required />
      {categories.length > 0 && (
        <select className={fieldClass} value={categoryId} onChange={(e) => setCategoryId(e.target.value)} aria-label={t('new.categoryLabel')}>
          <option value="">{t('new.categoryNone')}</option>
          {categories.map((c) => <option key={c.id} value={String(c.id)}>{c.name}</option>)}
        </select>
      )}
      <Textarea label={t('new.bodyLabel')} placeholder={t('new.bodyPlaceholder')} value={body} onChange={(e) => setBody(e.target.value)} maxLength={5000} />
      {create.error && <p className="error-text" role="alert">{create.error.message}</p>}
      <Button type="submit" loading={create.isPending} disabled={Boolean(me.user) && title.trim().length < 5}>
        {me.user ? t('new.submit') : t('embed.guestSignInPost')}
      </Button>
    </form>
  )
}
