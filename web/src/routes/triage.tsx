import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, Redirect } from 'wouter'
import { commentsQuery, meQuery, postQuery, triageQuery } from '../api/queries'
import type { Category, StatusDef } from '../api/types'
import { AdminActions } from '../components/AdminActions'
import { Avatar } from '../components/Avatar'
import { buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { ArrowLeftIcon, CommentIcon, SlidersIcon, SparkleIcon, TriangleUpIcon } from '../components/Icons'
import { ImageGallery } from '../components/ImageGallery'
import { Markdown } from '../components/Markdown'
import { StatusBadge } from '../components/StatusBadge'
import { postParam, timeAgo } from '../components/text'
import { useT } from '../i18n'
import { useDocumentTitle } from '../router'
import s from './triage.module.css'

const BUCKETS = [
  { key: 'new', label: 'triage.new' },
  { key: 'needsReply', label: 'triage.needsReply' },
  { key: 'stale', label: 'triage.stale' },
  { key: 'ready', label: 'triage.ready' },
] as const

type BucketKey = (typeof BUCKETS)[number]['key']

export function TriagePage() {
  const t = useT()
  const { data: me } = useSuspenseQuery(meQuery)
  useDocumentTitle(t('triage.pageTitle'))

  if (!me.user) {
    return <Redirect to="/signin?redirect=/admin" replace />
  }
  if (!me.user.isAdmin) {
    return (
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
    )
  }

  return <TriageBoard categories={me.site?.categories ?? []} statuses={me.site?.statuses ?? []} />
}

function TriageBoard({ categories, statuses }: { categories: Category[]; statuses: StatusDef[] }) {
  const t = useT()
  const { data } = useSuspenseQuery(triageQuery)
  const [bucket, setBucket] = useState<BucketKey>(() => BUCKETS.find((b) => data[b.key].count > 0)?.key ?? 'new')
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const current = data[bucket]
  const activeId = current.posts.some((p) => p.id === selectedId)
    ? selectedId
    : current.posts[0]?.id ?? null
  const total = data.new.count + data.needsReply.count + data.stale.count + data.ready.count

  function chooseBucket(next: BucketKey) {
    setBucket(next)
    setSelectedId(null)
  }

  // After saving, keep the queue moving: select the next row, then the previous
  // one if the saved item was last, instead of jumping back to the top.
  function advance(id: number) {
    const idx = current.posts.findIndex((p) => p.id === id)
    setSelectedId(current.posts[idx + 1]?.id ?? current.posts[idx - 1]?.id ?? null)
  }

  return (
    <div className={s.page}>
      <div className={s.headRow}>
        <Link href="/" className="back">
          <ArrowLeftIcon size={14} />
          <span>{t('common.allIdeas')}</span>
        </Link>
        <Link href="/admin/settings" className={buttonClass('secondary', false, 'sm')}>
          <SlidersIcon size={14} />
          <span>{t('triage.settings')}</span>
        </Link>
      </div>

      <header className="page-head">
        <h1>{t('triage.pageTitle')}</h1>
        <p className="lead">{t('triage.lead')}</p>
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
            {BUCKETS.map((b) => {
              const count = data[b.key].count
              return (
                <button
                  key={b.key}
                  type="button"
                  aria-pressed={bucket === b.key}
                  className={`${s.tab} ${bucket === b.key ? s.tabActive : ''}`}
                  onClick={() => chooseBucket(b.key)}
                >
                  <span>{t(b.label)}</span>
                  <span className={s.tabCount}>{count}</span>
                </button>
              )
            })}
          </div>

          <div className={s.layout}>
            <section className={s.queue} aria-label={t(bucketLabel(bucket))}>
              {current.posts.length === 0 ? (
                <p className={`${s.empty} muted small`}>{t('triage.bucketEmpty')}</p>
              ) : (
                <div className={s.queueList}>
                  {current.posts.map((p) => (
                    <button
                      key={p.id}
                      type="button"
                      className={`${s.row} ${p.id === activeId ? s.rowActive : ''}`}
                      onClick={() => setSelectedId(p.id)}
                      aria-current={p.id === activeId ? 'true' : undefined}
                    >
                      <span className={s.rowTitle}>{p.title}</span>
                      <span className={s.rowMeta}>
                        <StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} />
                        <span className={s.metric} aria-label={t('triage.votes', { n: p.votes })}>
                          <TriangleUpIcon size={11} />
                          {p.votes}
                        </span>
                        {p.comments > 0 && (
                          <span className={s.metric}>
                            <CommentIcon size={11} />
                            {p.comments}
                          </span>
                        )}
                        <span>{timeAgo(p.createdAt)}</span>
                      </span>
                    </button>
                  ))}
                </div>
              )}
              {current.count > current.posts.length && (
                <p className="muted small">
                  {t('triage.showingLatest', { shown: current.posts.length, total: current.count })}
                </p>
              )}
            </section>

            <section className={s.detail} aria-label={t('triage.detail')}>
              {activeId ? (
                <TriageDetail
                  id={activeId}
                  categories={categories}
                  statuses={statuses}
                  onSaved={advance}
                  onMerged={advance}
                />
              ) : (
                <p className={`${s.empty} muted small`}>{t('triage.selectIdea')}</p>
              )}
            </section>
          </div>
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
}: {
  id: number
  categories: Category[]
  statuses: StatusDef[]
  onSaved: (id: number) => void
  onMerged: (id: number) => void
}) {
  const t = useT()
  const { data: post, isLoading, isError } = useQuery({ ...postQuery(id), enabled: id > 0 })
  const { data: comments = [] } = useQuery({ ...commentsQuery(id), enabled: id > 0 })

  if (isError || (!isLoading && !post)) {
    return <p className={`${s.empty} muted small`}>{t('triage.loadError')}</p>
  }
  if (isLoading || !post) return <p className={`${s.empty} muted small`}>{t('common.loading')}</p>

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
          key={post.id}
          post={post}
          categories={categories}
          statuses={statuses}
          submitLabel={t('triage.save')}
          defaultPublish
          onSaved={(res) => onSaved(res.id)}
          onMerged={() => onMerged(post.id)}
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

