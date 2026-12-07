import { useEffect, useState, type FormEvent } from 'react'
import { COMMENT_EDIT_WINDOW_MS, type Comment } from '../api/types'
import { useT } from '../i18n'
import { Avatar } from './Avatar'
import { Button } from './Button'
import { Textarea } from './Field'
import { ImageGallery } from './ImageGallery'
import { Markdown } from './Markdown'
import { timeAgo } from './text'
import s from './CommentItem.module.css'

/** True while the author can still fix this comment; re-renders when the window closes. */
function useEditable(comment: Comment, isOwn: boolean): boolean {
  const deadline = new Date(comment.createdAt).getTime() + COMMENT_EDIT_WINDOW_MS
  const [open, setOpen] = useState(() => isOwn && Date.now() < deadline)
  useEffect(() => {
    if (!isOwn) return setOpen(false)
    const left = deadline - Date.now()
    setOpen(left > 0)
    if (left <= 0) return
    const id = window.setTimeout(() => setOpen(false), left)
    return () => window.clearTimeout(id)
  }, [deadline, isOwn])
  return open
}

export function CommentItem({
  comment,
  canDelete,
  onDelete,
  isOwn = false,
  onEdit,
}: {
  comment: Comment
  canDelete: boolean
  onDelete: () => void
  isOwn?: boolean
  /** Saves new text; resolves when saved, rejects with a message to show. */
  onEdit?: (body: string) => Promise<unknown>
}) {
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(comment.body)
  const [saving, setSaving] = useState(false)
  const [editError, setEditError] = useState('')
  const canEdit = useEditable(comment, isOwn) && Boolean(onEdit)
  const t = useT()

  function startEdit() {
    setDraft(comment.body)
    setEditError('')
    setEditing(true)
  }

  async function saveEdit(e: FormEvent) {
    e.preventDefault()
    if (!onEdit || saving) return
    if (draft.trim() === comment.body.trim()) return setEditing(false)
    setSaving(true)
    setEditError('')
    try {
      await onEdit(draft)
      setEditing(false)
    } catch (err) {
      setEditError(err instanceof Error ? err.message : t('error.unknown'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className={s.item}>
      <div className={s.head}>
        <div className={s.authorRow}>
          <Avatar name={comment.author.name} size="md" isAdmin={comment.author.isAdmin} />
          <span className={s.author}>{comment.author.name}</span>
          {comment.author.isAdmin && <span className={s.team}>{t('settings.admin')}</span>}
          <span className={s.dot} aria-hidden="true">
            ·
          </span>
          <span>{timeAgo(comment.createdAt)}</span>
          {comment.editedAt && (
            <span className={s.edited} title={new Date(comment.editedAt).toLocaleString()}>
              {t('comment.edited')}
            </span>
          )}
        </div>
        <div className={s.tools}>
          {canEdit && !editing && !confirmDelete && (
            <Button variant="ghost" size="sm" onClick={startEdit} aria-label={t('comment.editAria')}>
              {t('comment.edit')}
            </Button>
          )}
          {canDelete && !confirmDelete && !editing && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setConfirmDelete(true)}
              aria-label={t('comment.deleteAria')}
            >
              {t('comment.delete')}
            </Button>
          )}
        </div>
      </div>
      {editing ? (
        <form className={s.editForm} onSubmit={saveEdit}>
          <Textarea
            aria-label={t('comment.editAria')}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') setEditing(false)
              if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) void saveEdit(e)
            }}
            maxLength={2000}
            counter
            rows={3}
            autoFocus
            error={editError || undefined}
          />
          <div className={s.editActions}>
            <Button variant="ghost" size="sm" type="button" onClick={() => setEditing(false)}>
              {t('comment.cancel')}
            </Button>
            <Button size="sm" type="submit" loading={saving} disabled={!draft.trim()}>
              {t('comment.save')}
            </Button>
          </div>
        </form>
      ) : (
        <div className={`${s.body} prose`}>
          <Markdown text={comment.body} />
        </div>
      )}
      <ImageGallery attachments={comment.attachments} />
      {confirmDelete && (
        <div className={s.confirm} role="group" aria-label={t('comment.confirmGroup')}>
          <span className={s.confirmText}>{t('comment.confirm')}</span>
          <Button
            variant="danger"
            size="sm"
            onClick={() => {
              setConfirmDelete(false)
              onDelete()
            }}
          >
            {t('comment.yesDelete')}
          </Button>
          <Button variant="ghost" size="sm" autoFocus onClick={() => setConfirmDelete(false)}>
            {t('comment.cancel')}
          </Button>
        </div>
      )}
    </div>
  )
}
