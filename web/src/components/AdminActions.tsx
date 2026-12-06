import { useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { similarQuery, useMergePost, useRefreshPost, useSetStatus } from '../api/queries'
import { DEFAULT_STATUSES, isStatusKind, type Category, type Post, type Status, type StatusDef, type StatusResult } from '../api/types'
import { useT } from '../i18n'
import { useUnsavedChanges } from '../useUnsavedChanges'
import { Button } from './Button'
import { fieldClass, Input, Textarea } from './Field'
import { toast } from './Toast'
import s from './AdminActions.module.css'

interface Props {
  post: Post
  categories: Category[]
  statuses?: StatusDef[]
  submitLabel?: string
  /** Triage wants Done to publish by default; the post page should not. */
  defaultPublish?: boolean
  onSaved?: (result: StatusResult) => void
  onMerged?: () => void
  /** Lets a surrounding drawer warn before closing over unsaved edits. */
  onDirtyChange?: (dirty: boolean) => void
}

/** The admin status/response/merge form, shared by the post page and triage. */
export function AdminActions({
  post,
  categories,
  statuses,
  submitLabel,
  defaultPublish = false,
  onSaved,
  onMerged,
  onDirtyChange,
}: Props) {
  const t = useT()
  const [status, setStatus] = useState<Status>(post.status)
  const [categoryId, setCategoryId] = useState(post.category ? String(post.category.id) : '')
  const [response, setResponse] = useState(post.response ?? '')
  const initialKind = post.statusKind ?? (isStatusKind(post.status) ? post.status : 'open')
  const [publish, setPublish] = useState(
    Boolean(defaultPublish && initialKind === 'done' && !post.changelogPublishedAt && (post.response ?? '').trim()),
  )
  const [mergeQuery, setMergeQuery] = useState('')
  const [confirmMerge, setConfirmMerge] = useState<{ id: number; title: string } | null>(null)
  const prevPublished = useRef(Boolean(post.changelogPublishedAt))
  const publishTouched = useRef(false)
  const save = useSetStatus(post.id)
  const refreshPost = useRefreshPost()
  const merge = useMergePost(post.id)
  const { data: candidates = [] } = useQuery(similarQuery(mergeQuery))
  const mergeCandidates = candidates.filter((c) => c.id !== post.id)
  const published = Boolean(post.changelogPublishedAt)
  const base = statuses?.length ? statuses : DEFAULT_STATUSES
  const selected = base.find((s) => s.slug === status)
  const options = selected
    ? base
    : [
        ...base,
        {
          slug: status,
          name: post.statusName ?? '',
          kind: post.statusKind ?? (isStatusKind(status) ? status : 'open'),
          position: 999,
          postCount: 0,
        },
      ]
  const isDone = (selected?.kind ?? post.statusKind ?? (isStatusKind(status) ? status : undefined)) === 'done'
  const canPublish = response.trim() !== ''
  const wantsPublish = isDone && !published && publish && canPublish
  const dirty =
    status !== post.status ||
    response.trim() !== (post.response ?? '') ||
    categoryId !== (post.category ? String(post.category.id) : '')
  useUnsavedChanges(dirty, t('common.unsavedLeave'))
  useEffect(() => {
    onDirtyChange?.(dirty)
  }, [dirty, onDirtyChange])
  useEffect(() => {
    if (categoryId && !categories.some((c) => String(c.id) === categoryId)) setCategoryId('')
  }, [categories, categoryId])
  useEffect(() => {
    if (!statuses?.length || status === post.status) return
    if (!statuses.some((s) => s.slug === status)) setStatus(post.status)
  }, [statuses, status, post.status])

  // While the admin has not touched the box, derive it from the response: Done
  // with a note defaults on. A manual toggle wins until publish/unpublish.
  useEffect(() => {
    const wasPublished = prevPublished.current
    prevPublished.current = published
    if (!isDone) {
      publishTouched.current = false
      setPublish(false)
      return
    }
    if (published) {
      publishTouched.current = false
      setPublish(false)
      return
    }
    if (wasPublished) {
      // An explicit unpublish stays off until the admin asks again.
      publishTouched.current = true
      setPublish(false)
      return
    }
    if (!canPublish) {
      setPublish(false)
      return
    }
    if (!publishTouched.current) setPublish(Boolean(defaultPublish))
  }, [isDone, published, defaultPublish, canPublish])

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (save.isPending) return
    const statusChanged = status !== post.status
    const responseChanged = response !== (post.response ?? '')
    save.mutate(
      {
        status,
        response,
        categoryId: categoryId ? Number(categoryId) : null,
        ...(wantsPublish ? { publishChangelog: true } : {}),
        ...(post.updatedAt
          ? { expectedUpdatedAt: Math.floor(Date.parse(post.updatedAt) / 1000) }
          : {}),
      },
      {
        onSuccess: (res) => {
          if (res.failed > 0) toast.error(t('admin.updatedEmailFailed', { n: res.failed }))
          else if (wantsPublish && res.changelogPublished)
            toast.info(t(!statusChanged && !responseChanged ? 'admin.changelogPublished' : 'admin.updatedPublished'))
          else toast.info(t('admin.updated'))
          onSaved?.(res)
        },
        onError: (e) => {
          toast.error(e.message)
          // The next save should use the server's fresh version.
          refreshPost(post.id)
        },
      },
    )
  }

  return (
    <>
      <form className={`stack ${s.form}`} onSubmit={onSubmit}>
        <div>
          <label className="small muted" htmlFor="admin-status" style={{ display: 'block', marginBottom: 6 }}>
            {t('admin.statusLabel')}
          </label>
          <select
            id="admin-status"
            className={fieldClass}
            value={status}
            onChange={(e) => setStatus(e.target.value as Status)}
          >
            {options.map((st) => (
              <option key={st.slug} value={st.slug}>
                {st.name.trim() || t(`status.${st.kind}`)}
              </option>
            ))}
          </select>
        </div>
        {categories.length > 0 && (
          <div>
            <label className="small muted" htmlFor="admin-category" style={{ display: 'block', marginBottom: 6 }}>
              {t('new.categoryLabel')}
            </label>
            <select
              id="admin-category"
              className={fieldClass}
              value={categoryId}
              onChange={(e) => setCategoryId(e.target.value)}
            >
              <option value="">{t('new.categoryNone')}</option>
              {categories.map((c) => (
                <option key={c.id} value={String(c.id)}>
                  {c.name}
                </option>
              ))}
            </select>
          </div>
        )}
        <Textarea
          label={t('admin.responseLabel')}
          placeholder={t('admin.responsePlaceholder')}
          value={response}
          onChange={(e) => setResponse(e.target.value)}
          maxLength={5000}
          counter
          style={{ minHeight: 88 }}
        />
        {isDone && !published && (
          <label className={s.publish}>
            <input
              type="checkbox"
              checked={publish}
              disabled={!canPublish}
              onChange={(e) => {
                publishTouched.current = true
                setPublish(e.target.checked)
              }}
            />
            <span>
              <span>{t('admin.publishChangelog')}</span>
              <span className="muted small">{canPublish ? t('admin.publishHint') : t('admin.publishNeedsResponse')}</span>
            </span>
          </label>
        )}
        {isDone && published && (
          <p className={`small muted ${s.published}`}>
            {t('admin.publishedNote')}
            {!canPublish && ` ${t('admin.publishNeedsResponse')}`}
          </p>
        )}
        {save.error && (
          <p className="error-text" role="alert">
            {save.error.message}
          </p>
        )}
        <div className={s.actions}>
          <Button type="submit" loading={save.isPending}>
            {submitLabel ?? t('admin.saveStatus')}
          </Button>
        </div>
      </form>

      {!post.mergedInto && (
        <div className={s.mergeBox}>
          <Input
            label={t('admin.mergeLabel')}
            placeholder={t('admin.mergePlaceholder')}
            value={mergeQuery}
            onChange={(e) => setMergeQuery(e.target.value)}
            maxLength={120}
          />
          {mergeCandidates.length > 0 && (
            <div className={s.mergeList}>
              {mergeCandidates.map((cand) => (
                <div key={cand.id} className={s.mergeItem}>
                  <span>{cand.title}</span>
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    disabled={merge.isPending}
                    onClick={() => setConfirmMerge({ id: cand.id, title: cand.title })}
                  >
                    {t('admin.mergeBtn')}
                  </Button>
                </div>
              ))}
            </div>
          )}
          {merge.error && (
            <p className="error-text" role="alert">
              {merge.error.message}
            </p>
          )}
          {confirmMerge && (
            <div className={s.confirm} role="group" aria-label={t('admin.mergeBtn')}>
              <span className={s.confirmText}>{t('admin.mergeConfirm', { title: confirmMerge.title })}</span>
              <Button
                type="button"
                variant="danger"
                size="sm"
                loading={merge.isPending}
                onClick={() =>
                  merge.mutate(confirmMerge.id, {
                    onSuccess: () => {
                      setConfirmMerge(null)
                      setMergeQuery('')
                      toast.info(t('admin.merged'))
                      onMerged?.()
                    },
                  })
                }
              >
                {t('admin.yesMerge')}
              </Button>
              <Button type="button" variant="ghost" size="sm" autoFocus onClick={() => setConfirmMerge(null)}>
                {t('comment.cancel')}
              </Button>
            </div>
          )}
        </div>
      )}
    </>
  )
}
