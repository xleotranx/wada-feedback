import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, type SyntheticEvent } from 'react'
import { Link } from 'wouter'
import { meQuery, postQuery, roadmapQuery, useSetStatus } from '../api/queries'
import { type Post, type Status } from '../api/types'
import { Button, buttonClass } from '../components/Button'
import { Textarea } from '../components/Field'
import { CommentIcon } from '../components/Icons'
import { StatusBadge } from '../components/StatusBadge'
import { toast } from '../components/Toast'
import { VoteButton } from '../components/VoteButton'
import { postParam } from '../components/text'
import { useT } from '../i18n'
import { useDocumentTitle } from '../router'
import s from './roadmap.module.css'

const COLUMNS: Status[] = ['planned', 'in_progress', 'done']

/** Statuses a roadmap card can move to — the column it is already in is not offered. */
export function moveTargets(status: Status): Status[] {
  return COLUMNS.filter((st) => st !== status)
}

export function RoadmapPage() {
  const t = useT()
  const { data } = useSuspenseQuery(roadmapQuery)
  const { data: me } = useQuery(meQuery)
  const canMove = Boolean(me?.user?.isAdmin)
  useDocumentTitle(t('common.roadmap'))
  const columns: Array<{ status: Status; posts: Post[] }> = [
    { status: 'planned', posts: data.planned },
    { status: 'in_progress', posts: data.inProgress },
    { status: 'done', posts: data.done },
  ]
  return (
    <div className="wide">
      <header className="page-head">
        <h1>{t('common.roadmap')}</h1>
        <p className="lead">{t('roadmap.lead')}</p>
      </header>

      <div className={s.grid}>
        {columns.map((col) => (
          <section key={col.status} className={s.col} aria-label={t(`status.${col.status}`)}>
            <div className={s.colHead}>
              <StatusBadge status={col.status} />
              <span
                className={s.count}
                aria-label={t(col.posts.length === 1 ? 'ideas.one' : 'ideas.other', { n: col.posts.length })}
              >
                {col.posts.length}
              </span>
            </div>
            <div className={s.colBody}>
              {col.posts.length === 0 ? (
                <p className={`${s.empty} small`}>{t('roadmap.nothing')}</p>
              ) : (
                col.posts.map((p) => (
                  <article key={p.id} className={s.card}>
                    <div className={s.cardMain}>
                      <Link href={`/p/${postParam(p)}`} className={s.title}>
                        {p.title}
                      </Link>
                      {p.comments > 0 && (
                        <span className={s.comments} aria-label={t(p.comments === 1 ? 'comments.one' : 'comments.other', { n: p.comments })}>
                          <CommentIcon size={12} />
                          <span>{p.comments}</span>
                        </span>
                      )}
                      {canMove && <MoveControl post={p} />}
                    </div>
                    <VoteButton post={p} size="sm" />
                  </article>
                ))
              )}
            </div>
          </section>
        ))}
      </div>
    </div>
  )
}

/** Admins move a card between columns from a popover over the card (the board is public). */
function MoveControl({ post }: { post: Post }) {
  const t = useT()
  const qc = useQueryClient()
  const setStatus = useSetStatus(post.id)
  const details = useRef<HTMLDetailsElement>(null)
  // null = untouched, so the stored response shows through until the admin edits it.
  const [draft, setDraft] = useState<string | null>(null)
  const [stored, setStored] = useState('')
  const response = draft ?? stored
  const targets = moveTargets(post.status)

  // A popover light-dismisses; <details> only closes on its summary.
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
  function onToggle(e: SyntheticEvent<HTMLDetailsElement>) {
    const el = e.currentTarget
    if (!el.open) return
    setDraft(null)
    setStored('')
    void qc
      .ensureQueryData(postQuery(post.id))
      .then((p) => setStored(p.response ?? ''))
      .catch((err: Error) => toast.error(err.message))
    el.querySelector('textarea')?.focus()
  }

  async function move(to: Status) {
    try {
      const saved = draft ?? (await qc.ensureQueryData(postQuery(post.id))).response ?? ''
      setStatus.mutate(
        { status: to, response: saved },
        {
          onSuccess: () => {
            if (details.current) details.current.open = false
            setDraft(null)
            toast.info(t('roadmap.moved', { status: t(`status.${to}`) }))
          },
          onError: (e) => toast.error(e.message),
        },
      )
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('roadmap.loadError'))
    }
  }

  return (
    <details className={s.move} ref={details} onToggle={onToggle}>
      <summary className={`${buttonClass('ghost', false, 'sm')} ${s.summary}`}>{t('roadmap.move')}</summary>
      <div className={s.panel}>
        <Textarea
          label={t('roadmap.responseLabel')}
          placeholder={t('roadmap.responsePlaceholder')}
          value={response}
          onChange={(e) => setDraft(e.target.value)}
          maxLength={5000}
          style={{ minHeight: 64 }}
        />
        <p className={s.moveLabel}>{t('roadmap.moveTo')}</p>
        <div className={s.moveTargets}>
          {targets.map((st) => (
            <Button
              key={st}
              variant="secondary"
              size="sm"
              disabled={setStatus.isPending}
              onClick={() => move(st)}
            >
              {t(`status.${st}`)}
            </Button>
          ))}
        </div>
        <p className={s.moveNote}>{t('roadmap.moveNote')}</p>
      </div>
    </details>
  )
}
