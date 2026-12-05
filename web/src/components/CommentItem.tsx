import { useState } from 'react'
import type { Comment } from '../api/types'
import { useT } from '../i18n'
import { Avatar } from './Avatar'
import { Button } from './Button'
import { ImageGallery } from './ImageGallery'
import { Markdown } from './Markdown'
import { timeAgo } from './text'
import s from './CommentItem.module.css'

export function CommentItem({
  comment,
  canDelete,
  onDelete,
}: {
  comment: Comment
  canDelete: boolean
  onDelete: () => void
}) {
  const [confirmDelete, setConfirmDelete] = useState(false)
  const t = useT()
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
        </div>
        {canDelete && !confirmDelete && (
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
      <div className={`${s.body} prose`}>
        <Markdown text={comment.body} />
      </div>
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
