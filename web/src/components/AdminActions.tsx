import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { postEventsQuery, similarQuery, useMergePost, useRefreshPost, useSetChangelogPublished, useSetStatus } from '../api/queries'
import { DEFAULT_STATUSES, isStatusKind, type Category, type Post, type PostEvent, type Status, type StatusDef, type StatusResult } from '../api/types'
import { useT } from '../i18n'
import { useUnsavedChanges } from '../useUnsavedChanges'
import { Button } from './Button'
import { fieldClass, Input, Textarea } from './Field'
import { timeAgo } from './text'
import { toast } from './Toast'
import s from './AdminActions.module.css'

interface Props {
  post: Post; categories: Category[]; statuses?: StatusDef[]; submitLabel?: string; defaultPublish?: boolean
  onSaved?: (result: StatusResult) => void; onMerged?: () => void; onDirtyChange?: (dirty: boolean) => void
}

export function AdminActions({ post, categories, statuses, submitLabel, defaultPublish = false, onSaved, onMerged, onDirtyChange }: Props) {
  const t = useT()
  const [status, setStatus] = useState<Status>(post.status)
  const [categoryId, setCategoryId] = useState(post.category ? String(post.category.id) : '')
  const [response, setResponse] = useState(post.response ?? '')
  const initialKind = post.statusKind ?? (isStatusKind(post.status) ? post.status : 'open')
  const [publish, setPublish] = useState(Boolean(defaultPublish && initialKind === 'done' && !post.changelogPublishedAt && (post.response ?? '').trim()))
  const [mergeQuery, setMergeQuery] = useState('')
  const [confirmMerge, setConfirmMerge] = useState<{ id: number; title: string } | null>(null)
  const prevPublished = useRef(Boolean(post.changelogPublishedAt)), publishTouched = useRef(false)
  const save = useSetStatus(post.id), refreshPost = useRefreshPost(), merge = useMergePost(post.id), setPublished = useSetChangelogPublished(post.id)
  const { data: candidates = [] } = useQuery(similarQuery(mergeQuery))
  const mergeCandidates = candidates.filter((c) => c.id !== post.id)
  const published = Boolean(post.changelogPublishedAt)
  const base = statuses?.length ? statuses : DEFAULT_STATUSES
  const selected = base.find((st) => st.slug === status)
  const options = selected ? base : [...base, { slug: status, name: post.statusName ?? '', kind: post.statusKind ?? (isStatusKind(status) ? status : 'open'), position: 999, postCount: 0 }]
  const isDone = (selected?.kind ?? post.statusKind ?? (isStatusKind(status) ? status : undefined)) === 'done'
  const canPublish = response.trim() !== '', wantsPublish = isDone && !published && publish && canPublish
  const dirty = status !== post.status || response.trim() !== (post.response ?? '') || categoryId !== (post.category ? String(post.category.id) : '')

  useUnsavedChanges(dirty, t('common.unsavedLeave'))
  useEffect(() => { onDirtyChange?.(dirty) }, [dirty, onDirtyChange])
  useEffect(() => { if (categoryId && !categories.some((c) => String(c.id) === categoryId)) setCategoryId('') }, [categories, categoryId])
  useEffect(() => { if (statuses?.length && status !== post.status && !statuses.some((st) => st.slug === status)) setStatus(post.status) }, [statuses, status, post.status])
  useEffect(() => {
    const wasPublished = prevPublished.current
    prevPublished.current = published
    if (!isDone || published) { publishTouched.current = false; setPublish(false); return }
    if (wasPublished) { publishTouched.current = true; setPublish(false); return }
    if (!canPublish) { setPublish(false); return }
    if (!publishTouched.current) setPublish(Boolean(defaultPublish))
  }, [isDone, published, defaultPublish, canPublish])

  if (post.mergedInto) return <DecisionHistory postId={post.id} statuses={statuses} />

  function onSubmit(e: FormEvent) {
    e.preventDefault(); if (save.isPending) return
    const statusChanged = status !== post.status, responseChanged = response !== (post.response ?? '')
    save.mutate({
      status, response, categoryId: categoryId ? Number(categoryId) : null,
      ...(wantsPublish ? { publishChangelog: true } : {}),
      ...(post.updatedAt ? { expectedUpdatedAt: Math.floor(Date.parse(post.updatedAt) / 1000) } : {}),
    }, {
      onSuccess: (res) => {
        if (res.failed > 0) toast.error(t('admin.updatedEmailFailed', { n: res.failed }))
        else if (wantsPublish && res.changelogPublished) toast.info(t(!statusChanged && !responseChanged ? 'admin.changelogPublished' : 'admin.updatedPublished'))
        else toast.info(t('admin.updated'))
        onSaved?.(res)
      },
      onError: (err) => { toast.error(err.message); refreshPost(post.id) },
    })
  }

  return (
    <>
      <form className={`stack ${s.form}`} onSubmit={onSubmit}>
        <div>
          <label className="small muted" htmlFor="admin-status" style={{ display: 'block', marginBottom: 6 }}>{t('admin.statusLabel')}</label>
          <select id="admin-status" className={fieldClass} value={status} onChange={(e) => setStatus(e.target.value as Status)}>
            {options.map((st) => <option key={st.slug} value={st.slug}>{st.name.trim() || t(`status.${st.kind}`)}</option>)}
          </select>
        </div>
        {categories.length > 0 && (
          <div>
            <label className="small muted" htmlFor="admin-category" style={{ display: 'block', marginBottom: 6 }}>{t('new.categoryLabel')}</label>
            <select id="admin-category" className={fieldClass} value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
              <option value="">{t('new.categoryNone')}</option>
              {categories.map((c) => <option key={c.id} value={String(c.id)}>{c.name}</option>)}
            </select>
          </div>
        )}
        <Textarea label={t('admin.responseLabel')} placeholder={t('admin.responsePlaceholder')} value={response}
          onChange={(e) => setResponse(e.target.value)} maxLength={5000} counter style={{ minHeight: 88 }} />
        {isDone && !published && (
          <label className={s.publish}>
            <input type="checkbox" checked={publish} disabled={!canPublish} onChange={(e) => { publishTouched.current = true; setPublish(e.target.checked) }} />
            <span><span>{t('admin.publishChangelog')}</span><span className="muted small">{canPublish ? t('admin.publishHint') : t('admin.publishNeedsResponse')}</span></span>
          </label>
        )}
        {isDone && published && (
          <div className={s.published}>
            <p className="small muted">{t('admin.publishedNote')}{!canPublish && ` ${t('admin.publishNeedsResponse')}`}</p>
            <Button type="button" variant="ghost" size="sm" loading={setPublished.isPending} onClick={() => {
              if (!setPublished.isPending) setPublished.mutate(false, {
                onSuccess: () => toast.info(t('admin.changelogUnpublished')),
                onError: (err) => toast.error(err.message),
              })
            }}>{t('admin.changelogUnpublish')}</Button>
          </div>
        )}
        {save.error && <p className="error-text" role="alert">{save.error.message}</p>}
        <div className={s.actions}><Button type="submit" loading={save.isPending}>{submitLabel ?? t('admin.saveStatus')}</Button></div>
      </form>
      <DecisionHistory postId={post.id} statuses={statuses} />
      {!post.mergedInto && (
        <div className={s.mergeBox}>
          <Input label={t('admin.mergeLabel')} placeholder={t('admin.mergePlaceholder')} value={mergeQuery} onChange={(e) => setMergeQuery(e.target.value)} maxLength={120} />
          {mergeCandidates.length > 0 && (
            <div className={s.mergeList}>
              {mergeCandidates.map((cand) => (
                <div key={cand.id} className={s.mergeItem}>
                  <span>{cand.title}</span>
                  <Button type="button" variant="secondary" size="sm" disabled={merge.isPending} onClick={() => setConfirmMerge({ id: cand.id, title: cand.title })}>
                    {t('admin.mergeBtn')}
                  </Button>
                </div>
              ))}
            </div>
          )}
          {merge.error && <p className="error-text" role="alert">{merge.error.message}</p>}
          {confirmMerge && (
            <div className={s.confirm} role="group" aria-label={t('admin.mergeBtn')}>
              <span className={s.confirmText}>{t('admin.mergeConfirm', { title: confirmMerge.title })}</span>
              <Button type="button" variant="danger" size="sm" loading={merge.isPending} onClick={() => merge.mutate(confirmMerge.id, {
                onSuccess: () => { setConfirmMerge(null); setMergeQuery(''); toast.info(t('admin.merged')); onMerged?.() },
              })}>{t('admin.yesMerge')}</Button>
              <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setConfirmMerge(null)}>{t('comment.cancel')}</Button>
            </div>
          )}
        </div>
      )}
    </>
  )
}

function DecisionHistory({ postId, statuses }: { postId: number; statuses?: StatusDef[] }) {
  const t = useT()
  const [open, setOpen] = useState(false)
  const history = useQuery({ ...postEventsQuery(postId), enabled: open })
  const events = history.data?.events ?? []

  function statusName(slug?: string, kind?: string) {
    if (!slug) return ''
    const found = statuses?.find((st) => st.slug === slug)
    if (found) return found.name.trim() || t(`status.${found.kind}`)
    if (isStatusKind(kind)) return t(`status.${kind}`)
    return t('admin.statusGone')
  }

  function eventLabel(ev: PostEvent) {
    switch (ev.kind) {
      case 'created':
        return t('admin.eventCreated')
      case 'status':
      case 'status_moved':
        return ev.fromStatus
          ? t('admin.eventStatus', { from: statusName(ev.fromStatus, ev.fromKind), to: statusName(ev.toStatus, ev.toKind) })
          : t('admin.eventStatusNew', { to: statusName(ev.toStatus, ev.toKind) })
      case 'response':
        return t('admin.eventResponse')
      case 'response_cleared':
        return t('admin.eventResponseCleared')
      case 'merge':
        return t('admin.eventMerge')
      case 'changelog':
        return ev.toStatus === 'published' ? t('admin.eventChangelogPublished') : t('admin.eventChangelogUnpublished')
      default:
        return t('admin.eventUnknown')
    }
  }

  return (
    <details className={s.history} onToggle={(ev) => setOpen(ev.currentTarget.open)}>
      <summary className={s.historySummary}>{t('admin.history')}</summary>
      {open && history.isPending && <p className="small muted">{t('common.loading')}</p>}
      {open && history.isError && (
        <div>
          <p className="error-text" role="alert">{t('admin.historyError')}</p>
          <Button type="button" variant="ghost" size="sm" loading={history.isFetching} onClick={() => { void history.refetch() }}>
            {t('errorBoundary.retry')}
          </Button>
        </div>
      )}
      {open && history.isSuccess && events.length === 0 && <p className="small muted">{t('admin.historyEmpty')}</p>}
      {open && events.length > 0 && (
        <>
          <ol className={s.historyList}>
            {events.map((ev) => (
              <li key={ev.id} className={s.historyItem}>
                <span>{eventLabel(ev)}</span>
                <span className={s.historyMeta}>
                  {ev.actorName || t('admin.system')} ·{' '}
                  <time dateTime={ev.createdAt} title={new Date(ev.createdAt).toLocaleString()}>{timeAgo(ev.createdAt)}</time>
                </span>
              </li>
            ))}
          </ol>
          {history.data?.hasMore && <p className="small muted">{t('admin.historyTruncated')}</p>}
        </>
      )}
    </details>
  )
}
