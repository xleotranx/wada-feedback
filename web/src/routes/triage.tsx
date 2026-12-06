import { useInfiniteQuery, useQuery, useSuspenseInfiniteQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Link, Redirect } from 'wouter'
import { commentsQuery, meQuery, postQuery, triageBucketQuery } from '../api/queries'
import type { Category, StatusDef } from '../api/types'
import { AdminActions } from '../components/AdminActions'
import { AdminTabs } from '../components/AdminTabs'
import { Avatar } from '../components/Avatar'
import { Button } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { ArrowLeftIcon, ChevronDownIcon, CommentIcon, SparkleIcon, TriangleUpIcon, XIcon } from '../components/Icons'
import { ImageGallery } from '../components/ImageGallery'
import { Markdown } from '../components/Markdown'
import { lockPageScroll } from '../components/scrollLock'
import { StatusBadge } from '../components/StatusBadge'
import { postParam, timeAgo } from '../components/text'
import { useT } from '../i18n'
import { buildUrl, useDocumentTitle, useSearchParams } from '../router'
import s from './triage.module.css'

const BUCKETS = [
  { key: 'new', label: 'triage.new', short: 'triage.new' },
  { key: 'needsReply', label: 'triage.needsReply', short: 'triage.needsReplyShort' },
  { key: 'stale', label: 'triage.stale', short: 'triage.stale' },
  { key: 'ready', label: 'triage.ready', short: 'triage.readyShort' },
] as const

type BucketKey = (typeof BUCKETS)[number]['key']

export function TriagePage() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  useDocumentTitle(t('triage.pageTitle'))

  if (!me.user) {
    return (
      <Redirect
        to={buildUrl('/signin', { redirect: window.location.pathname + window.location.search })}
        replace
      />
    )
  }
  if (!me.user.isAdmin) {
    return (
      <>
        <h1 className="visually-hidden">{t('triage.pageTitle')}</h1>
        <EmptyState
          title={t('error.forbidden')}
          body={t('triage.forbiddenBody')}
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

  return <TriageBoard categories={me.site?.categories ?? []} statuses={me.site?.statuses ?? []} />
}

function TriageBoard({ categories, statuses }: { categories: Category[]; statuses: StatusDef[] }) {
  const t = useT()
  const params = useSearchParams()
  const newQuery = useSuspenseInfiniteQuery(triageBucketQuery('new'))
  const needsReplyQuery = useSuspenseInfiniteQuery(triageBucketQuery('needsReply'))
  const staleQuery = useSuspenseInfiniteQuery(triageBucketQuery('stale'))
  const readyQuery = useSuspenseInfiniteQuery(triageBucketQuery('ready'))
  const queries = {
    new: newQuery,
    needsReply: needsReplyQuery,
    stale: staleQuery,
    ready: readyQuery,
  } as const
  const counts = {
    new: newQuery.data.pages[0]?.count ?? 0,
    needsReply: needsReplyQuery.data.pages[0]?.count ?? 0,
    stale: staleQuery.data.pages[0]?.count ?? 0,
    ready: readyQuery.data.pages[0]?.count ?? 0,
  }
  const [bucket, setBucket] = useState<BucketKey>(() => {
    if (params.bucket && BUCKETS.some((b) => b.key === params.bucket)) return params.bucket as BucketKey
    return BUCKETS.find((b) => counts[b.key] > 0)?.key ?? 'new'
  })
  const [selectedId, setSelectedId] = useState<number | null>(() => {
    const id = Number(params.post)
    return Number.isInteger(id) && id > 0 ? id : null
  })
  const [detailOpen, setDetailOpen] = useState(selectedId !== null)
  const adminDirty = useRef(false)
  const closeRef = useRef<HTMLButtonElement>(null)
  const panelRef = useRef<HTMLElement>(null)
  const currentQuery = queries[bucket]
  const currentPosts = currentQuery.data.pages.flatMap((page) => page.posts)
  const currentCount = currentQuery.data.pages[0]?.count ?? 0
  const total = counts.new + counts.needsReply + counts.stale + counts.ready
  const activeId = detailOpen ? selectedId : null

  function syncUrl(nextBucket: BucketKey, postId?: number | null) {
    window.history.replaceState(null, '', buildUrl('/admin', {
      bucket: nextBucket === 'new' ? undefined : nextBucket,
      post: postId ? String(postId) : undefined,
    }))
  }

  function canDiscard() {
    return (
      !adminDirty.current ||
      typeof window.confirm !== 'function' ||
      window.confirm(t('common.unsavedLeave'))
    )
  }

  function onAdminDirty(dirty: boolean) {
    adminDirty.current = dirty
  }

  function chooseBucket(next: BucketKey) {
    if (!canDiscard()) return
    setBucket(next)
    setSelectedId(null)
    setDetailOpen(false)
    adminDirty.current = false
    syncUrl(next)
  }

  function selectPost(id: number) {
    if (id !== selectedId && !canDiscard()) return
    if (id !== selectedId) adminDirty.current = false
    setSelectedId(id)
    setDetailOpen(true)
    syncUrl(bucket, id)
  }

  function loadMore() {
    const previous = currentPosts.length
    void currentQuery.fetchNextPage().then(() => {
      requestAnimationFrame(() => {
        const rows = document.querySelectorAll<HTMLElement>('[data-post-id]')
        ;(rows[previous] ?? rows[rows.length - 1])?.focus()
      })
    }).catch(() => {})
  }

  function closePanel(focus: 'row' | 'tab' = 'row', force = false) {
    if (!force && !canDiscard()) return
    const id = selectedId
    setDetailOpen(false)
    setSelectedId(null)
    adminDirty.current = false
    syncUrl(bucket)
    requestAnimationFrame(() => {
      const target = focus === 'row' && id
        ? document.querySelector<HTMLElement>(`[data-post-id="${id}"]`)
        : null
      ;(target ?? document.querySelector<HTMLElement>(`[data-bucket="${bucket}"]`))?.focus()
    })
  }

  // After saving, keep the queue moving: select the next row, then the previous
  // one if the saved item was last, instead of jumping back to the top.
  function advance(id: number) {
    const idx = currentPosts.findIndex((p) => p.id === id)
    const next = currentPosts[idx + 1]?.id ?? currentPosts[idx - 1]?.id ?? null
    if (!next) {
      closePanel('tab', true)
      return
    }
    adminDirty.current = false
    setSelectedId(next)
    syncUrl(bucket, next)
  }

  useEffect(() => {
    if (!detailOpen) return
    const panel = panelRef.current
    closeRef.current?.focus()
    const unlock = lockPageScroll()

    function onKeyDown(event: KeyboardEvent) {
      if (event.defaultPrevented) return
      if (event.key === 'Escape') {
        closePanel()
        return
      }
      if (event.key !== 'Tab' || !panel) return
      const items = [...panel.querySelectorAll<HTMLElement>(
        'a[href], button:not([disabled]), textarea, input, select, [tabindex]:not([tabindex="-1"])',
      )].filter((el) => el.offsetParent !== null)
      const first = items[0]
      const last = items[items.length - 1]
      if (!first || !last) return
      if (!panel.contains(document.activeElement)) {
        event.preventDefault()
        ;(event.shiftKey ? last : first).focus()
        return
      }
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }

    document.addEventListener('keydown', onKeyDown)
    return () => {
      unlock()
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [detailOpen, selectedId, bucket])

  return (
    <div className={`${s.page} wide`}>
      <AdminTabs />

      <header className="page-head">
        <h1>{t('triage.pageTitle')}</h1>
      </header>

      {total === 0 ? (
        <EmptyState
          icon={<SparkleIcon size={18} />}
          title={t('triage.emptyTitle')}
          body={t('triage.emptyBody')}
        />
      ) : (
        <>
          <div className={s.tabs} role="group" aria-label={t('triage.buckets')}>
            {BUCKETS.map((b) => (
              <button
                key={b.key}
                type="button"
                data-bucket={b.key}
                aria-pressed={bucket === b.key}
                className={`${s.tab} ${bucket === b.key ? s.tabActive : ''}`}
                onClick={() => chooseBucket(b.key)}
              >
                <span className={s.tabLabel}>{t(b.label)}</span>
                <span className={s.tabShort}>{t(b.short)}</span>
                <span className={s.tabCount}>{counts[b.key]}</span>
              </button>
            ))}
          </div>

          {currentCount > 0 && (
            <div className={s.queueStatus}>
              <span className="small muted">
                {t('triage.showingLatest', { shown: currentPosts.length, total: currentCount })}
              </span>
            </div>
          )}

          <section className={s.queue} aria-label={t(bucketLabel(bucket))}>
            {currentPosts.length === 0 ? (
              <p className={`${s.empty} muted small`}>{t('triage.bucketEmpty')}</p>
            ) : (
              <div className={s.list}>
                <div className={s.listHead} aria-hidden="true">
                  <span>{t('triage.colIdea')}</span>
                  <span>{t('triage.colStatus')}</span>
                  <span>{t('triage.colVotes')}</span>
                  <span>{t('triage.colComments')}</span>
                  <span>{t('triage.colAge')}</span>
                  <span />
                </div>
                {currentPosts.map((p) => (
                  <button
                    key={p.id}
                    type="button"
                    data-post-id={p.id}
                    className={`${s.row} ${p.id === activeId ? s.rowActive : ''}`}
                    onClick={() => selectPost(p.id)}
                    aria-current={p.id === activeId ? 'true' : undefined}
                  >
                    <span className={s.rowMain}>
                      <span className={s.rowTitle}>{p.title}</span>
                      <span className={s.rowMeta}>
                        <span className={s.rowStatus}>
                          <StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} />
                        </span>
                        <span className={s.rowMetric} aria-label={t('triage.votes', { n: p.votes })}>
                          <TriangleUpIcon size={11} />
                          {p.votes}
                        </span>
                        <span className={s.rowMetric} aria-label={t('triage.commentCount', { n: p.comments })}>
                          <CommentIcon size={11} />
                          {p.comments}
                        </span>
                        <span className={s.rowAge}>{timeAgo(p.createdAt)}</span>
                      </span>
                    </span>
                    <ChevronDownIcon size={14} className={s.rowChevron} />
                  </button>
                ))}
                {currentQuery.hasNextPage && currentCount > currentPosts.length && (
                  <div className={s.loadMoreRow}>
                    {currentQuery.isFetchNextPageError && (
                      <span className="error-text small" role="alert">
                        {t('triage.loadMoreError')}
                      </span>
                    )}
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      loading={currentQuery.isFetchingNextPage}
                      onClick={loadMore}
                    >
                      {t('triage.loadMore')}
                    </Button>
                  </div>
                )}
              </div>
            )}
          </section>

          {detailOpen && activeId && (
            <>
              <div className={s.backdrop} onClick={() => closePanel()} aria-hidden="true" />
              <aside
                ref={panelRef}
                className={s.panel}
                role="dialog"
                aria-modal="true"
                aria-label={t('triage.detail')}
              >
                <header className={s.panelHead}>
                  <span className={s.panelTitle}>{t('triage.detail')}</span>
                  <button
                    ref={closeRef}
                    type="button"
                    className={s.panelClose}
                    onClick={() => closePanel()}
                    aria-label={t('triage.closePanel')}
                  >
                    <XIcon size={18} />
                  </button>
                </header>
                <div key={activeId} className={s.panelBody}>
                  <TriageDetail
                    id={activeId}
                    categories={categories}
                    statuses={statuses}
                    onSaved={advance}
                    onMerged={advance}
                    onDirtyChange={onAdminDirty}
                  />
                </div>
              </aside>
            </>
          )}
        </>
      )}
    </div>
  )
}

function TriageDetail({
  id,
  categories,
  statuses,
  onSaved,
  onMerged,
  onDirtyChange,
}: {
  id: number
  categories: Category[]
  statuses: StatusDef[]
  onSaved: (id: number) => void
  onMerged: (id: number) => void
  onDirtyChange: (dirty: boolean) => void
}) {
  const t = useT()
  const { data: post, isLoading, isError } = useQuery({ ...postQuery(id), enabled: id > 0 })
  const { data: commentPages } = useInfiniteQuery({ ...commentsQuery(id), enabled: id > 0 })
  const comments = commentPages ? [...commentPages.pages].reverse().flatMap((page) => page.comments) : []

  if (isError || (!isLoading && !post)) {
    return (
      <p className={`${s.empty} muted small`} role="alert">
        {t('triage.loadError')}
      </p>
    )
  }
  if (isLoading || !post) {
    return (
      <p className={`${s.empty} muted small`} role="status">
        {t('common.loading')}
      </p>
    )
  }

  return (
    <article className={s.card}>
      <header className={s.detailHead}>
        <h2 className={s.detailTitle}>{post.title}</h2>
        <div className={s.detailMeta}>
          <StatusBadge status={post.status} name={post.statusName} kind={post.statusKind} />
          <Avatar name={post.author.name} size="sm" isAdmin={post.author.isAdmin} />
          <span>{post.author.name}</span>
          <span aria-hidden="true">·</span>
          <span>{timeAgo(post.createdAt)}</span>
          <Link href={`/p/${postParam(post)}`} className={s.fullLink}>
            {t('triage.openIdea')}
          </Link>
        </div>
      </header>

      {post.body && (
        <div className="prose">
          <Markdown text={post.body} />
        </div>
      )}
      <ImageGallery attachments={post.attachments} />

      <div className={s.composer}>
        <AdminActions
          key={`${post.id}-${post.updatedAt ?? ''}`}
          post={post}
          categories={categories}
          statuses={statuses}
          submitLabel={t('triage.save')}
          defaultPublish
          onSaved={(res) => onSaved(res.id)}
          onMerged={() => onMerged(post.id)}
          onDirtyChange={onDirtyChange}
        />
        <p className={`small muted ${s.notifyHint}`}>{t('triage.notifyHint')}</p>
      </div>

      {comments.length > 0 && (
        <section className={s.comments} aria-label={t('post.commentsAria')}>
          <h3 className={s.commentsTitle}>{t(comments.length === 1 ? 'comments.one' : 'comments.other', { n: comments.length })}</h3>
          {comments.map((c) => (
            <div key={c.id} className={s.comment}>
              <Avatar name={c.author.name} size="sm" isAdmin={c.author.isAdmin} />
              <div className={s.commentBody}>
                <div className={s.commentHead}>
                  <span className={s.commentAuthor}>{c.author.name}</span>
                  <span>{timeAgo(c.createdAt)}</span>
                </div>
                <div className="prose">
                  <Markdown text={c.body} />
                </div>
                <ImageGallery attachments={c.attachments} />
              </div>
            </div>
          ))}
        </section>
      )}
    </article>
  )
}

function bucketLabel(bucket: BucketKey) {
  return BUCKETS.find((b) => b.key === bucket)!.label
}

