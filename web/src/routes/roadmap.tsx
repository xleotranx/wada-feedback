import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { Suspense, useEffect, useRef, useState, type SyntheticEvent } from 'react'
import { Link } from 'wouter'
import { meQuery, postQuery, roadmapQuery, useRefreshPost, useSetStatus } from '../api/queries'
import { DEFAULT_STATUSES, isStatusKind, type Post, type StatusDef, type StatusKind } from '../api/types'
import { Button, buttonClass } from '../components/Button'
import { EmptyState } from '../components/EmptyState'
import { Textarea } from '../components/Field'
import { ChevronDownIcon, CommentIcon, PlusIcon, SparkleIcon } from '../components/Icons'
import { StatusBadge } from '../components/StatusBadge'
import { toast } from '../components/Toast'
import { VoteButton } from '../components/VoteButton'
import { plainText, postParam } from '../components/text'
import { useT } from '../i18n'
import { buildUrl, useDocumentTitle } from '../router'
import s from './roadmap.module.css'

const COLUMNS: StatusKind[] = ['planned', 'in_progress', 'done']

/** Statuses a roadmap card can move to — the column it is already in is not offered. */
export function moveTargets(kind: StatusKind, statuses: StatusDef[] = DEFAULT_STATUSES): StatusDef[] {
  // Offer every status in the other roadmap stages, not just the first one.
  return statuses.filter((s) => s.kind !== kind && COLUMNS.includes(s.kind))
}

/**
 * The full list behind a column. The roadmap shows a slice (done is capped),
 * so every column links to the board filter where the whole list lives.
 */
export function columnLink(kind: StatusKind): string {
  return kind === 'done'
    ? buildUrl('/', { statusKind: 'done', sort: 'new' })
    : buildUrl('/', { statusKind: kind })
}

export function columnLinkLabel(kind: StatusKind): 'roadmap.allPlanned' | 'roadmap.allInProgress' | 'roadmap.allShipped' {
  if (kind === 'planned') return 'roadmap.allPlanned'
  if (kind === 'in_progress') return 'roadmap.allInProgress'
  return 'roadmap.allShipped'
}

export function RoadmapPage() {
  return (
    <Suspense fallback={<RoadmapSkeleton />}>
      <RoadmapBoard />
    </Suspense>
  )
}

function RoadmapBoard() {
  const t = useT()
  const { data } = useSuspenseQuery(roadmapQuery)
  const { data: me } = useQuery(meQuery)
  const canMove = Boolean(me?.user?.isAdmin)
  const statuses = me?.site?.statuses?.length ? me.site.statuses : DEFAULT_STATUSES
  useDocumentTitle(t('common.roadmap'))
  const columns: Array<{ kind: 'planned' | 'in_progress' | 'done'; posts: Post[] }> = [
    { kind: 'planned', posts: data.planned },
    { kind: 'in_progress', posts: data.inProgress },
    { kind: 'done', posts: data.done },
  ]
  const count = (kind: 'planned' | 'in_progress' | 'done') => {
    const counts = data.counts
    if (!counts) return columns.find((col) => col.kind === kind)?.posts.length ?? 0
    return kind === 'in_progress' ? counts.inProgress : counts[kind]
  }
  const empty = columns.every((col) => count(col.kind) === 0)

  return (
    <div className="wide">
      <header className="page-head">
        <h1>{t('common.roadmap')}</h1>
        <p className="lead">{t('roadmap.lead')}</p>
      </header>

      {empty ? (
        <EmptyState
          icon={<SparkleIcon size={18} />}
          title={t('roadmap.emptyTitle')}
          body={t('roadmap.emptyBody')}
          action={
            <Link href="/new" className={buttonClass('primary')}>
              <PlusIcon size={15} />
              <span>{t('board.shareIdea')}</span>
            </Link>
          }
        />
      ) : (
        <div className={s.grid}>
          {columns.map((col) => (
            <section
              key={col.kind}
              className={s.col}
              aria-label={statuses.find((s) => s.kind === col.kind)?.name.trim() || t(`status.${col.kind}`)}
            >
              <div className={s.colHead}>
                <StatusBadge
                  status={statuses.find((s) => s.kind === col.kind)?.slug ?? col.kind}
                  name={statuses.find((s) => s.kind === col.kind)?.name}
                  kind={col.kind}
                />
                <span
                  className={s.count}
                  aria-label={t(count(col.kind) === 1 ? 'ideas.one' : 'ideas.other', { n: count(col.kind) })}
                >
                  {count(col.kind)}
                </span>
              </div>
              <div className={s.colBody}>
                {col.posts.length === 0 ? (
                  <p className={`${s.empty} small`}>{t('roadmap.nothing')}</p>
                ) : (
                  col.posts.map((p) => (
                    <article key={p.id} className={s.card}>
                      <div className={s.cardTop}>
                        <div className={s.cardMain}>
                          <Link href={`/p/${postParam(p)}`} className={s.title}>
                            {p.title}
                          </Link>
                          {(p.statusName || p.comments > 0) && (
                            <span className={s.cardMeta}>
                              {p.statusName && (
                                <StatusBadge status={p.status} name={p.statusName} kind={p.statusKind} />
                              )}
                              {p.comments > 0 && (
                                <span
                                  className={s.comments}
                                  aria-label={t(p.comments === 1 ? 'comments.one' : 'comments.other', { n: p.comments })}
                                >
                                  <CommentIcon size={12} />
                                  <span>{p.comments}</span>
                                </span>
                              )}
                            </span>
                          )}
                        </div>
                        <VoteButton post={p} showLabel={false} />
                      </div>
                      {p.response && <ResponsePreview text={p.response} />}
                      {canMove && <MoveControl post={p} statuses={statuses} />}
                    </article>
                  ))
                )}
              </div>
              {col.posts.length > 0 && (
                <Link href={columnLink(col.kind)} className={s.seeAll}>
                  {t(columnLinkLabel(col.kind))}
                </Link>
              )}
            </section>
          ))}
        </div>
      )}

      {data.declined && data.declined.length > 0 && (
        <details className={s.declined}>
          <summary className={s.declinedHead}>
            <ChevronDownIcon size={13} className={s.declinedChevron} />
            <span>{t('roadmap.notPlanned')}</span>
            <span className={s.count}>{data.counts?.declined ?? data.declined.length}</span>
          </summary>
          <p className={`${s.declinedLead} small muted`}>{t('roadmap.notPlannedLead')}</p>
          <ul className={s.declinedList}>
            {data.declined.map((p) => (
              <li key={p.id} className={s.declinedItem}>
                <Link href={`/p/${postParam(p)}`} className={s.title}>
                  {p.title}
                </Link>
                {p.response && <ResponsePreview text={p.response} />}
              </li>
            ))}
          </ul>
          {(data.counts?.declined ?? 0) > data.declined.length && (
            <Link href={buildUrl('/', { statusKind: 'declined', sort: 'new' })} className={s.seeAll}>
              {t('roadmap.allNotPlanned')}
            </Link>
          )}
        </details>
      )}
    </div>
  )
}

/** The team's official response, clamped to a couple of lines on the card. */
function ResponsePreview({ text }: { text: string }) {
  const t = useT()
  return (
    <p className={s.response}>
      <SparkleIcon size={12} className={s.responseIcon} />
      <span className="visually-hidden">{t('roadmap.teamSays')} </span>
      <span>{plainText(text)}</span>
    </p>
  )
}

/** Admins move a card between columns from a panel under the card (the board is public). */
function MoveControl({ post, statuses }: { post: Post; statuses: StatusDef[] }) {
  const t = useT()
  const qc = useQueryClient()
  const setStatus = useSetStatus(post.id)
  const refreshPost = useRefreshPost()
  const details = useRef<HTMLDetailsElement>(null)
  const moving = useRef(false)
  // null = untouched, so the stored response shows through until the admin edits it.
  const [draft, setDraft] = useState<string | null>(null)
  const [stored, setStored] = useState('')
  // A move emails everyone, so the first click only asks; the second one sends.
  const [pending, setPending] = useState<StatusDef | null>(null)
  const response = draft ?? stored
  const kind = post.statusKind ?? (isStatusKind(post.status) ? post.status : 'open')
  const targets = moveTargets(kind, statuses)

  // The panel light-dismisses; <details> only closes on its summary.
  useEffect(() => {
    const ref = details.current
    if (!ref) return
    const el: HTMLDetailsElement = ref
    function onPointerDown(e: PointerEvent) {
      if (el.open && !el.contains(e.target as Node)) el.open = false
    }
    function onKeyDown(e: KeyboardEvent) {
      if (e.key !== 'Escape' || !el.open) return
      el.open = false
      el.querySelector('summary')?.focus()
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [])

  // Roadmap cards carry no response text; load it on open, or a move would wipe the official response.
  // A response the admin already typed survives closing and reopening the panel.
  function onToggle(e: SyntheticEvent<HTMLDetailsElement>) {
    const el = e.currentTarget
    if (!el.open) return
    setPending(null)
    if (draft === null) {
      setStored('')
      void qc
        .ensureQueryData(postQuery(post.id))
        .then((p) => setStored(p.response ?? ''))
        .catch((err: Error) => toast.error(err.message))
    }
    el.querySelector('textarea')?.focus()
  }

  async function move(to: StatusDef) {
    if (moving.current) return
    moving.current = true
    try {
      const current = await qc.ensureQueryData(postQuery(post.id))
      setStatus.mutate(
        {
          status: to.slug,
          response: draft ?? current.response ?? '',
          ...(current.updatedAt
            ? { expectedUpdatedAt: Math.floor(Date.parse(current.updatedAt) / 1000) }
            : {}),
        },
        {
          onSuccess: (res) => {
            moving.current = false
            if (details.current) {
              details.current.open = false
              details.current.querySelector('summary')?.focus()
            }
            setDraft(null)
            setPending(null)
            const label = to.name.trim() || t(`status.${to.kind}`)
            if (res.failed > 0) {
              toast.error(t('roadmap.emailFailed', { n: res.failed }))
            } else if (res.notified > 0) {
              const key = res.notified === 1 ? 'roadmap.movedEmailedOne' : 'roadmap.movedEmailed'
              toast.info(t(key, { status: label, n: res.notified }))
            } else {
              toast.info(t('roadmap.moved', { status: label }))
            }
          },
          onError: (e) => {
            moving.current = false
            toast.error(e.message)
            refreshPost(post.id)
          },
        },
      )
    } catch (e) {
      moving.current = false
      toast.error(e instanceof Error ? e.message : t('roadmap.loadError'))
    }
  }

  return (
    <details className={s.move} ref={details} onToggle={onToggle}>
      <summary className={`${buttonClass('secondary', false, 'sm')} ${s.summary}`}>
        <ChevronDownIcon size={13} className={s.summaryChevron} />
        <span>{t('roadmap.move')}</span>
        <span className="visually-hidden">{post.title}</span>
      </summary>
      <div className={s.panel}>
        <Textarea
          label={t('roadmap.responseLabel')}
          placeholder={t('roadmap.responsePlaceholder')}
          value={response}
          onChange={(e) => setDraft(e.target.value)}
          maxLength={5000}
          style={{ minHeight: 64 }}
        />
        {pending ? (
          <div className={s.confirm} role="group" aria-label={t('roadmap.confirmGroup')}>
            <p className={s.confirmText}>
              {t('roadmap.moveConfirm', { status: pending.name.trim() || t(`status.${pending.kind}`) })}
            </p>
            <div className={s.moveTargets}>
              <Button
                variant="primary"
                size="sm"
                loading={setStatus.isPending}
                disabled={setStatus.isPending}
                onClick={() => move(pending)}
              >
                {t('roadmap.confirmMove', { status: pending.name.trim() || t(`status.${pending.kind}`) })}
              </Button>
              <Button variant="ghost" size="sm" autoFocus onClick={() => setPending(null)}>
                {t('common.cancel')}
              </Button>
            </div>
          </div>
        ) : (
          <>
            <p className={s.moveLabel}>{t('roadmap.moveTo')}</p>
            <div className={s.moveTargets}>
              {targets.map((st) => (
                <Button key={st.slug} variant="secondary" size="sm" onClick={() => setPending(st)}>
                  {st.name.trim() || t(`status.${st.kind}`)}
                </Button>
              ))}
            </div>
            <p className={s.moveNote}>{t('roadmap.moveNote')}</p>
          </>
        )}
      </div>
    </details>
  )
}

/** Matches the three-column page, so the swap to content doesn't jump. */
function RoadmapSkeleton() {
  const t = useT()
  return (
    <div className="wide" aria-busy="true" aria-label={t('common.loading')}>
      <div className="page-head">
        <div className="skel-bar" style={{ width: 160, height: 30 }} />
        <div className="skel-bar" style={{ width: '52%', height: 16, marginTop: 10 }} />
      </div>
      <div className={s.skeletonCols}>
        {COLUMNS.map((kind) => (
          <div key={kind} className={s.skeletonCol}>
            <div className="skel-bar" style={{ width: '38%', height: 18 }} />
            <div className="skel-bar" style={{ width: '100%', height: 64 }} />
          </div>
        ))}
      </div>
    </div>
  )
}
