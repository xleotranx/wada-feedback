import { useInfiniteQuery, useQuery, useSuspenseInfiniteQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Link, Redirect } from 'wouter'
import { commentsQuery, meQuery, postQuery, postsQuery, triageBucketQuery, useBulkSetStatus } from '../api/queries'
import { DEFAULT_STATUSES, type Category, type Post, type StatusDef } from '../api/types'
import { AdminActions } from '../components/AdminActions'
import { AdminTabs } from '../components/AdminTabs'
import { Avatar } from '../components/Avatar'
import { Button } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { ArrowLeftIcon, ArrowRightIcon, ChevronDownIcon, CommentIcon, SearchIcon, SparkleIcon, TriangleUpIcon, XIcon } from '../components/Icons'
import { ImageGallery } from '../components/ImageGallery'
import { Markdown } from '../components/Markdown'
import { lockPageScroll } from '../components/scrollLock'
import { StatusBadge } from '../components/StatusBadge'
import { toast } from '../components/Toast'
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
  if (!me.user) return <Redirect to={buildUrl('/signin', { redirect: window.location.pathname + window.location.search })} replace />
  if (!me.user.isAdmin) {
    return (
      <>
        <h1 className="visually-hidden">{t('triage.pageTitle')}</h1>
        <EmptyState title={t('error.forbidden')} body={t('triage.forbiddenBody')} action={
          <Link href="/" className="back"><ArrowLeftIcon size={14} /><span>{t('common.allIdeas')}</span></Link>
        } />
      </>
    )
  }
  return <TriageBoard categories={me.site?.categories ?? []} statuses={me.site?.statuses ?? []} />
}

function TriageBoard({ categories, statuses }: { categories: Category[]; statuses: StatusDef[] }) {
  const t = useT()
  const params = useSearchParams()
  const queries = {
    new: useSuspenseInfiniteQuery(triageBucketQuery('new')),
    needsReply: useSuspenseInfiniteQuery(triageBucketQuery('needsReply')),
    stale: useSuspenseInfiniteQuery(triageBucketQuery('stale')),
    ready: useSuspenseInfiniteQuery(triageBucketQuery('ready')),
  } as const
  const counts: Record<BucketKey, number> = {
    new: queries.new.data.pages[0]?.count ?? 0, needsReply: queries.needsReply.data.pages[0]?.count ?? 0,
    stale: queries.stale.data.pages[0]?.count ?? 0, ready: queries.ready.data.pages[0]?.count ?? 0,
  }
  const [bucket, setBucket] = useState<BucketKey>(() =>
    params.bucket && BUCKETS.some((b) => b.key === params.bucket) ? (params.bucket as BucketKey) : BUCKETS.find((b) => counts[b.key] > 0)?.key ?? 'new')
  const [selectedId, setSelectedId] = useState<number | null>(() => { const id = Number(params.post); return Number.isInteger(id) && id > 0 ? id : null })
  const [detailOpen, setDetailOpen] = useState(selectedId !== null)
  const adminDirty = useRef(false), closeRef = useRef<HTMLButtonElement>(null), panelRef = useRef<HTMLElement>(null), panelBodyRef = useRef<HTMLDivElement>(null)
  const [searchText, setSearchText] = useState(''), [q, setQ] = useState('')
  useEffect(() => { const id = setTimeout(() => setQ(searchText.trim()), 250); return () => clearTimeout(id) }, [searchText])

  const searchQuery = useInfiniteQuery({ ...postsQuery({ q, sort: 'new' }), enabled: q !== '' })
  const searching = q !== ''
  const searchPosts = searchQuery.data?.pages.flatMap((pg) => pg.posts) ?? []
  const bucketQuery = queries[bucket]
  const currentPosts: Post[] = searching ? searchPosts : bucketQuery.data.pages.flatMap((pg) => pg.posts)
  const currentCount = searching ? searchPosts.length : (bucketQuery.data.pages[0]?.count ?? 0)
  const currentQuery = searching ? searchQuery : bucketQuery

  const [selected, setSelected] = useState<Set<number>>(new Set())
  const visibleIds = currentPosts.map((p) => p.id)
  const selectedVisible = visibleIds.filter((id) => selected.has(id))
  const allSelected = visibleIds.length > 0 && selectedVisible.length === visibleIds.length
  const statusOptions = statuses.length ? statuses : DEFAULT_STATUSES
  const [bulkStatus, setBulkStatus] = useState('')
  const [confirmBulk, setConfirmBulk] = useState(false)
  const [pendingDiscard, setPendingDiscard] = useState<(() => void) | null>(null)
  const pendingDiscardRef = useRef<(() => void) | null>(null)
  pendingDiscardRef.current = pendingDiscard
  const bulk = useBulkSetStatus()

  useEffect(() => { if (selectedVisible.length === 0) setConfirmBulk(false) }, [selectedVisible.length])
  useEffect(() => { if (pendingDiscard) panelBodyRef.current?.scrollTo({ top: 0 }) }, [pendingDiscard])

  const syncUrl = (b: BucketKey, postId?: number | null) =>
    window.history.replaceState(null, '', buildUrl('/admin', { bucket: b === 'new' ? undefined : b, post: postId ? String(postId) : undefined }))
  const guardDiscard = (action: () => void) => {
    if (!adminDirty.current) { action(); return }
    setPendingDiscard(() => action)
  }
  const total = counts.new + counts.needsReply + counts.stale + counts.ready
  const activeId = detailOpen ? selectedId : null
  const activeIndex = activeId === null ? -1 : currentPosts.findIndex((p) => p.id === activeId)

  function chooseBucket(next: BucketKey) {
    guardDiscard(() => {
      setSelected(new Set()); setSearchText(''); setQ(''); setBucket(next); setSelectedId(null); setDetailOpen(false)
      setPendingDiscard(null); setConfirmBulk(false); adminDirty.current = false; syncUrl(next)
    })
  }
  function selectPost(id: number) {
    if (id === selectedId) { setDetailOpen(true); syncUrl(bucket, id); return }
    guardDiscard(() => {
      adminDirty.current = false; setPendingDiscard(null); setSelectedId(id); setDetailOpen(true); syncUrl(bucket, id)
    })
  }
  function closePanel(focus: 'row' | 'tab' = 'row', force = false) {
    const run = () => {
      const id = selectedId
      setDetailOpen(false); setSelectedId(null); setPendingDiscard(null); adminDirty.current = false; syncUrl(bucket)
      requestAnimationFrame(() => {
        const target = focus === 'row' && id ? document.querySelector<HTMLElement>(`[data-post-id="${id}"]`) : null
        ;(target ?? document.querySelector<HTMLElement>(`[data-bucket="${bucket}"]`))?.focus()
      })
    }
    if (force) run(); else guardDiscard(run)
  }
  function advance(id: number) {
    const idx = currentPosts.findIndex((p) => p.id === id)
    const next = currentPosts[idx + 1]?.id ?? currentPosts[idx - 1]?.id ?? null
    if (!next) { closePanel('tab', true); return }
    adminDirty.current = false; setPendingDiscard(null); setSelectedId(next); syncUrl(bucket, next)
  }

  const selectPostRef = useRef(selectPost)
  selectPostRef.current = selectPost

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.key !== 'j' && e.key !== 'k') || e.metaKey || e.ctrlKey || e.altKey || pendingDiscardRef.current) return
      const tg = e.target as HTMLElement | null
      if (tg && (tg.tagName === 'INPUT' || tg.tagName === 'TEXTAREA' || tg.tagName === 'SELECT' || tg.isContentEditable)) return
      const ids = currentPosts.map((p) => p.id)
      if (!ids.length) return
      const step = e.key === 'j' ? 1 : -1
      e.preventDefault()
      if (detailOpen && selectedId !== null) { const next = ids[ids.indexOf(selectedId) + step]; if (next !== undefined) selectPostRef.current(next); return }
      const rows = [...document.querySelectorAll<HTMLElement>('[data-post-id]')]
      const at = rows.findIndex((el) => el === document.activeElement)
      rows[at === -1 ? (step > 0 ? 0 : rows.length - 1) : at + step]?.focus()
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [currentPosts, detailOpen, selectedId])

  useEffect(() => {
    if (!detailOpen) return
    const panel = panelRef.current
    closeRef.current?.focus()
    const unlock = lockPageScroll()
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented) return
      if (event.key === 'Escape') {
        if (pendingDiscardRef.current) { setPendingDiscard(null); return }
        closePanel(); return
      }
      if (event.key !== 'Tab' || !panel) return
      const items = [...panel.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), textarea, input, select, [tabindex]:not([tabindex="-1"])')].filter((el) => el.offsetParent !== null)
      const first = items[0], last = items[items.length - 1]
      if (!first || !last) return
      if (!panel.contains(document.activeElement)) { event.preventDefault(); (event.shiftKey ? last : first).focus(); return }
      if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus() }
      else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus() }
    }
    document.addEventListener('keydown', onKeyDown)
    return () => { unlock(); document.removeEventListener('keydown', onKeyDown) }
  }, [detailOpen, selectedId, bucket])

  return (
    <div className={`${s.page} wide`}>
      <AdminTabs />
      <header className="page-head"><h1>{t('triage.pageTitle')}</h1></header>
      {total === 0 ? (
        <EmptyState icon={<SparkleIcon size={18} />} title={t('triage.emptyTitle')} body={t('triage.emptyBody')} />
      ) : (
        <>
          <div className={s.tabs} role="group" aria-label={t('triage.buckets')}>
            {BUCKETS.map((b) => (
              <button key={b.key} type="button" data-bucket={b.key} aria-pressed={bucket === b.key}
                className={`${s.tab} ${bucket === b.key ? s.tabActive : ''}`} onClick={() => chooseBucket(b.key)}>
                <span className={s.tabLabel}>{t(b.label)}</span><span className={s.tabShort}>{t(b.short)}</span><span className={s.tabCount}>{counts[b.key]}</span>
              </button>
            ))}
          </div>
          <div className={s.queueStatus}>
            <span className="small muted" role="status">
              {searching ? (searchQuery.isPending ? t('common.loading') : t('triage.searchResults', { n: currentPosts.length }))
                : currentCount > 0 && t('triage.showingLatest', { shown: currentPosts.length, total: currentCount })}
            </span>
            <label className={s.search}>
              <SearchIcon size={14} /><span className="visually-hidden">{t('triage.searchLabel')}</span>
              <input type="search" value={searchText} placeholder={t('triage.searchPlaceholder')} onChange={(e) => setSearchText(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Escape' && searchText) { e.stopPropagation(); setSearchText('') } }} />
            </label>
          </div>
          {selectedVisible.length > 0 && (
            <div className={s.bulkBar} role="region" aria-label={t('triage.bulkRegion')}>
              {confirmBulk && bulkStatus ? (() => {
                const target = statusOptions.find((st) => st.slug === bulkStatus)
                const name = target?.name.trim() || (target ? t(`status.${target.kind}`) : bulkStatus)
                return (
                  <>
                    <span className={s.bulkCount}>{t('triage.bulkConfirm', { n: selectedVisible.length, status: name })}</span>
                    <Button type="button" size="sm" loading={bulk.isPending} onClick={() => {
                      bulk.mutate({ ids: selectedVisible, status: bulkStatus }, {
                        onSuccess: (res) => {
                          setSelected(new Set()); setBulkStatus(''); setConfirmBulk(false)
                          toast.info(res.failed.length ? t('triage.bulkPartial', { n: res.updated.length, failed: res.failed.length }) : t('triage.bulkDone', { n: res.updated.length, notified: res.notified }))
                        },
                        onError: (e) => toast.error(e.message),
                      })
                    }}>{t('triage.bulkApply')}</Button>
                    <Button type="button" variant="ghost" size="sm" onClick={() => setConfirmBulk(false)}>{t('common.cancel')}</Button>
                  </>
                )
              })() : (
                <>
                  <span className={s.bulkCount}>{t('triage.selected', { n: selectedVisible.length })}</span>
                  <select className={s.bulkSelect} value={bulkStatus} aria-label={t('triage.bulkStatus')} onChange={(e) => { setBulkStatus(e.target.value); setConfirmBulk(false) }}>
                    <option value="">{t('triage.bulkChoose')}</option>
                    {statusOptions.map((st) => <option key={st.slug} value={st.slug}>{st.name.trim() || t(`status.${st.kind}`)}</option>)}
                  </select>
                  <Button type="button" size="sm" disabled={!bulkStatus} onClick={() => setConfirmBulk(true)}>{t('triage.bulkApply')}</Button>
                  <Button type="button" variant="ghost" size="sm" onClick={() => { setSelected(new Set()); setConfirmBulk(false) }}>{t('triage.bulkClear')}</Button>
                </>
              )}
            </div>
          )}
          <section className={s.queue} aria-label={t(BUCKETS.find((b) => b.key === bucket)!.label)}>
            {searching && searchQuery.isError ? (
              <div className={s.empty} role="alert">
                <p className="error-text small">{t('error.unknown')}</p>
                <Button type="button" variant="secondary" size="sm" onClick={() => void searchQuery.refetch()}>{t('errorBoundary.retry')}</Button>
              </div>
            ) : currentPosts.length === 0 ? (
              <p className={`${s.empty} muted small`}>{searching ? (searchQuery.isPending ? '' : t('triage.searchEmpty')) : t('triage.bucketEmpty')}</p>
            ) : (
              <div className={s.list}>
                <div className={s.rowWrap}>
                  <label className={s.check}><input type="checkbox" checked={allSelected} onChange={() => { setConfirmBulk(false); setSelected(allSelected ? new Set() : new Set(visibleIds)) }} aria-label={t('triage.selectAll')} /></label>
                  <div className={s.listHead} aria-hidden="true">
                    <span>{t('triage.colIdea')}</span><span>{t('triage.colStatus')}</span><span>{t('triage.colVotes')}</span><span>{t('triage.colComments')}</span><span>{t('triage.colAge')}</span><span />
                  </div>
                </div>
                {currentPosts.map((p) => (
                  <div key={p.id} className={s.rowWrap}>
                    <label className={s.check}>
                      <input type="checkbox" checked={selected.has(p.id)} aria-label={t('triage.selectIdea', { title: p.title })}
                        onChange={() => { setConfirmBulk(false); setSelected((prev) => { const next = new Set(prev); next.has(p.id) ? next.delete(p.id) : next.add(p.id); return next }) }} />
                    </label>
                    <button type="button" data-post-id={p.id} className={`${s.row} ${p.id === activeId ? s.rowActive : ''}`}
                      onClick={() => selectPost(p.id)} aria-current={p.id === activeId ? 'true' : undefined}>
                      <span className={s.rowMain}>
                        <span className={s.rowTitle}>{p.title}</span>
                        <span className={s.rowMeta}>
                          <span className={s.rowStatus}><StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} /></span>
                          <span className={s.rowMetric} aria-label={t('triage.votes', { n: p.votes })}><TriangleUpIcon size={11} />{p.votes}</span>
                          <span className={s.rowMetric} aria-label={t('triage.commentCount', { n: p.comments })}><CommentIcon size={11} />{p.comments}</span>
                          <span className={s.rowAge}>{timeAgo(p.createdAt)}</span>
                        </span>
                      </span>
                      <ChevronDownIcon size={14} className={s.rowChevron} />
                    </button>
                  </div>
                ))}
                {currentQuery.hasNextPage && (searching || currentCount > currentPosts.length) && (
                  <div className={s.loadMoreRow}>
                    {currentQuery.isFetchNextPageError && <span className="error-text small" role="alert">{t('triage.loadMoreError')}</span>}
                    <Button type="button" variant="secondary" size="sm" loading={currentQuery.isFetchingNextPage} onClick={() => {
                      const prev = currentPosts.length
                      void currentQuery.fetchNextPage().then(() => requestAnimationFrame(() => {
                        const rows = document.querySelectorAll<HTMLElement>('[data-post-id]'); (rows[prev] ?? rows[rows.length - 1])?.focus()
                      })).catch(() => {})
                    }}>{t('triage.loadMore')}</Button>
                  </div>
                )}
              </div>
            )}
          </section>
          <p className={`${s.keysHint} small muted`}>{t('triage.keysHint')}</p>
          {detailOpen && activeId && (
            <>
              <div className={s.backdrop} onClick={() => closePanel()} aria-hidden="true" />
              <aside ref={panelRef} className={s.panel} role="dialog" aria-modal="true" aria-label={t('triage.detail')}>
                <header className={s.panelHead}>
                  <span className={s.panelTitle}>{t('triage.detail')}</span>
                  <div className={s.panelNav}>
                    <Button variant="ghost" size="sm" iconOnly disabled={activeIndex <= 0}
                      onClick={() => selectPost(currentPosts[activeIndex - 1]!.id)} aria-label={t('triage.previous')}>
                      <ArrowLeftIcon size={15} />
                    </Button>
                    <Button variant="ghost" size="sm" iconOnly disabled={activeIndex < 0 || activeIndex >= currentPosts.length - 1}
                      onClick={() => selectPost(currentPosts[activeIndex + 1]!.id)} aria-label={t('triage.next')}>
                      <ArrowRightIcon size={15} />
                    </Button>
                    <button ref={closeRef} type="button" className={s.panelClose} onClick={() => closePanel()} aria-label={t('triage.closePanel')}><XIcon size={18} /></button>
                  </div>
                </header>
                <div key={activeId} ref={panelBodyRef} className={s.panelBody}>
                  {pendingDiscard && (
                    <div className={s.discardBanner} role="alert" aria-label={t('triage.unsavedBanner')}>
                      <span className={s.discardText}>{t('triage.unsavedBanner')}</span>
                      <Button type="button" variant="danger" size="sm" onClick={() => { const fn = pendingDiscard; setPendingDiscard(null); adminDirty.current = false; fn() }}>
                        {t('triage.discardChanges')}
                      </Button>
                      <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setPendingDiscard(null)}>{t('post.keepEditing')}</Button>
                    </div>
                  )}
                  <TriageDetail id={activeId} categories={categories} statuses={statuses} onMerged={advance}
                    onDirtyChange={(d) => { adminDirty.current = d; if (!d) setPendingDiscard(null) }} />
                </div>
              </aside>
            </>
          )}
        </>
      )}
    </div>
  )
}

function TriageDetail({ id, categories, statuses, onMerged, onDirtyChange }: {
  id: number; categories: Category[]; statuses: StatusDef[]; onMerged: (id: number) => void; onDirtyChange: (d: boolean) => void
}) {
  const t = useT()
  const { data: post, isLoading, isError } = useQuery({ ...postQuery(id), enabled: id > 0 })
  const { data: commentPages } = useInfiniteQuery({ ...commentsQuery(id), enabled: id > 0 })
  const comments = commentPages ? [...commentPages.pages].reverse().flatMap((pg) => pg.comments) : []
  if (isError || (!isLoading && !post)) return <p className={`${s.empty} muted small`} role="alert">{t('triage.loadError')}</p>
  if (isLoading || !post) return <p className={`${s.empty} muted small`} role="status">{t('common.loading')}</p>
  return (
    <article className={s.card}>
      <header className={s.detailHead}>
        <h2 className={s.detailTitle}>{post.title}</h2>
        <div className={s.detailMeta}>
          <StatusBadge status={post.status} name={post.statusName} kind={post.statusKind} />
          <Avatar name={post.author.name} size="sm" isAdmin={post.author.isAdmin} />
          <span>{post.author.name}</span><span aria-hidden="true">·</span><span>{timeAgo(post.createdAt)}</span>
          <Link href={`/p/${postParam(post)}`} className={s.fullLink}>{t('triage.openIdea')}</Link>
        </div>
      </header>
      {post.body && <div className="prose"><Markdown text={post.body} /></div>}
      <ImageGallery attachments={post.attachments} />
      <div className={s.composer}>
        <AdminActions key={post.id} post={post} categories={categories} statuses={statuses}
          submitLabel={t('triage.save')} defaultPublish onMerged={() => onMerged(post.id)} onDirtyChange={onDirtyChange} />
      </div>
      {comments.length > 0 && (
        <section className={s.comments} aria-label={t('post.commentsAria')}>
          <h3 className={s.commentsTitle}>{t(comments.length === 1 ? 'comments.one' : 'comments.other', { n: comments.length })}</h3>
          {comments.map((c) => (
            <div key={c.id} className={s.comment}>
              <Avatar name={c.author.name} size="sm" isAdmin={c.author.isAdmin} />
              <div className={s.commentBody}>
                <div className={s.commentHead}><span className={s.commentAuthor}>{c.author.name}</span><span>{timeAgo(c.createdAt)}</span></div>
                <div className="prose"><Markdown text={c.body} /></div>
                <ImageGallery attachments={c.attachments} />
              </div>
            </div>
          ))}
        </section>
      )}
    </article>
  )
}
