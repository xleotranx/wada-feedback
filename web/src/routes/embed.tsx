import { useSuspenseInfiniteQuery, useSuspenseQuery } from '@tanstack/react-query'
import { Suspense, useEffect, useState, type FormEvent } from 'react'
import { Link, Redirect } from 'wouter'
import { changelogQuery, meQuery, postsQuery, useCreatePost, useRequestLink } from '../api/queries'
import { Button } from '../components/Button'
import { fieldClass, Input, Textarea } from '../components/Field'
import { ImageGallery } from '../components/ImageGallery'
import { PostRow } from '../components/PostRow'
import { toast } from '../components/Toast'
import { Markdown } from '../components/Markdown'
import { formatDate, postParam } from '../components/text'
import { getLang, useT } from '../i18n'
import { buildUrl, useDocumentTitle, useSearchParams } from '../router'
import s from './embed.module.css'

type EmbedTab = 'top' | 'changelog' | 'new'

export function EmbedPage() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  const params = useSearchParams()
  const [tab, setTab] = useState<EmbedTab>(() =>
    params.tab === 'new' || params.tab === 'changelog' ? params.tab : 'top',
  )
  useDocumentTitle(me.siteName || 'Feedback')

  // Tell the host widget how tall the content is; without this the iframe is
  // stuck at its initial height and scrolls inside the modal.
  useEffect(() => {
    const target = (() => {
      try {
        return new URL(document.referrer).origin
      } catch {
        return '*'
      }
    })()
    const send = () => {
      const height = Math.ceil(document.body.scrollHeight)
      window.parent?.postMessage({ type: 'wada-feedback:height', height }, target)
    }
    send()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(send)
    ro.observe(document.body)
    return () => ro.disconnect()
  }, [tab])

  if (me.site?.privateBoard && !me.user) {
    return <Redirect to={buildUrl('/signin', { redirect: buildUrl('/embed', params) })} replace />
  }

  return (
    <div className={s.wrap}>
      <header className={s.head}>
        <h1 className={s.brand}>{me.siteName || 'Feedback'}</h1>
        <a href="/" target="_blank" rel="noopener noreferrer" className={s.extLink}>
          {t('embed.openBoard')}
        </a>
      </header>

      <div className={s.tabs} role="group" aria-label={t('embed.tabsAria')}>
        <button
          type="button"
          aria-pressed={tab === 'top'}
          className={`${s.tab} ${tab === 'top' ? s.tabActive : ''}`}
          onClick={() => setTab('top')}
        >
          {t('embed.topIdeas')}
        </button>
        <button
          type="button"
          aria-pressed={tab === 'changelog'}
          className={`${s.tab} ${tab === 'changelog' ? s.tabActive : ''}`}
          onClick={() => setTab('changelog')}
        >
          {t('common.changelog')}
        </button>
        <button
          type="button"
          aria-pressed={tab === 'new'}
          className={`${s.tab} ${tab === 'new' ? s.tabActive : ''}`}
          onClick={() => setTab('new')}
        >
          {t('board.shareIdea')}
        </button>
      </div>

      <Suspense
        fallback={
          <p className="muted small" role="status">
            {t('common.loading')}
          </p>
        }
      >
        {tab === 'top' ? (
          <EmbedTopList />
        ) : tab === 'changelog' ? (
          <EmbedChangelog />
        ) : (
          <EmbedForm onCreated={() => setTab('top')} />
        )}
      </Suspense>
    </div>
  )
}

function EmbedTopList() {
  const t = useT()
  const { data } = useSuspenseInfiniteQuery(postsQuery({ sort: 'top' }))
  const posts = data.pages.flatMap((p) => p.posts).slice(0, 10)
  if (posts.length === 0) {
    return <p className="muted small">{t('board.emptyTitle')}</p>
  }
  return (
    <div className={s.listCard}>
      {posts.map((p) => (
        <PostRow key={p.id} post={p} />
      ))}
    </div>
  )
}

function EmbedChangelog() {
  const t = useT()
  const { data } = useSuspenseQuery(changelogQuery)
  const posts = data.posts
  if (posts.length === 0) {
    return <p className="muted small">{t('changelog.emptyTitle')}</p>
  }
  return (
    <div className={s.listCard}>
      {posts.slice(0, 5).map((p) => (
        <article key={p.id} className={s.changelogItem}>
          <div className={s.changelogTop}>
            <Link href={`/p/${postParam(p)}`} className={s.changelogTitle}>
              {p.title}
            </Link>
            {p.changelogPublishedAt && (
              <time className={s.changelogDate} dateTime={p.changelogPublishedAt}>
                {formatDate(p.changelogPublishedAt)}
              </time>
            )}
          </div>
          {p.response && (
            <div className={`${s.changelogResponse} small`}>
              <Markdown text={p.response} />
            </div>
          )}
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
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [email, setEmail] = useState('')
  const [sent, setSent] = useState(false)
  const create = useCreatePost()
  const reqLink = useRequestLink()

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (create.isPending || reqLink.isPending) return
    if (me.user && title.trim().length < 5) return
    if (!me.user) {
      reqLink.mutate(
        { email, redirect: '/embed?tab=new', lang: getLang() },
        { onSuccess: () => setSent(true) },
      )
      return
    }
    create.mutate(
      { title, body, categoryId: categoryId ? Number(categoryId) : null },
      {
        onSuccess: () => {
          toast.info(t('embed.posted'))
          setTitle('')
          setBody('')
          setCategoryId('')
          onCreated()
        },
      },
    )
  }

  if (sent) {
    return (
      <div className={s.formCard} role="status">
        <p className="small">
          {t('check.leadPrefix')} <strong>{email}</strong>
          {t('check.leadSuffix')}
        </p>
      </div>
    )
  }

  return (
    <form className={`stack ${s.formCard}`} onSubmit={onSubmit}>
      {me.user ? (
        <>
          <Input
            label={t('new.titleLabel')}
            placeholder={t('new.titlePlaceholder')}
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            minLength={5}
            maxLength={120}
            required
          />
          {categories.length > 0 && (
            <select
              className={fieldClass}
              value={categoryId}
              onChange={(e) => setCategoryId(e.target.value)}
              aria-label={t('new.categoryLabel')}
            >
              <option value="">{t('new.categoryNone')}</option>
              {categories.map((c) => (
                <option key={c.id} value={String(c.id)}>
                  {c.name}
                </option>
              ))}
            </select>
          )}
          <Textarea
            label={t('new.bodyLabel')}
            placeholder={t('new.bodyPlaceholder')}
            value={body}
            onChange={(e) => setBody(e.target.value)}
            maxLength={5000}
          />
          {create.error && (
            <p className="error-text" role="alert">
              {create.error.message}
            </p>
          )}
          <Button type="submit" loading={create.isPending} disabled={title.trim().length < 5}>
            {t('new.submit')}
          </Button>
        </>
      ) : (
        <>
          <p className="muted small">{t('signin.lead')}</p>
          <Input
            label={t('signin.emailLabel')}
            type="email"
            placeholder={t('signin.emailPlaceholder')}
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            error={reqLink.error?.message}
            required
          />
          <Button type="submit" loading={reqLink.isPending} disabled={!email.trim()}>
            {t('signin.submit')}
          </Button>
          <p className="muted small">
            <Link href={buildUrl('/signin', { redirect: '/embed?tab=new' })}>{t('common.signIn')}</Link>
          </p>
        </>
      )}
    </form>
  )
}
