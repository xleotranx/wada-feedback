import { useState } from 'react'
import type { Comment } from '../api/types'
import { Avatar } from './Avatar'
import { Button } from './Button'
import { Linkify, timeAgo } from './text'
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
  return (
    <div className={s.item}>
      <div className={s.head}>
        <div className={s.authorRow}>
          <Avatar name={comment.author.name} size="md" isAdmin={comment.author.isAdmin} />
          <span className={s.author}>{comment.author.name}</span>
          {comment.author.isAdmin && <span className={s.team}>Team</span>}
          <span className={s.dot} aria-hidden="true">
            ·
          </span>
          <span>{timeAgo(comment.createdAt)}</span>
        </div>
        {canDelete && !confirmDelete && (
          <Button variant="ghost" size="sm" onClick={() => setConfirmDelete(true)} aria-label="Delete comment">
            Delete
          </Button>
        )}
      </div>
      <p className={`${s.body} prose prewrap`}>
        <Linkify text={comment.body} />
      </p>
      {confirmDelete && (
        <div className={s.confirm} role="group" aria-label="Confirm delete">
          <span className={s.confirmText}>Delete this comment?</span>
          <Button
            variant="danger"
            size="sm"
            onClick={() => {
              setConfirmDelete(false)
              onDelete()
            }}
          >
            Yes, delete
          </Button>
          <Button variant="ghost" size="sm" autoFocus onClick={() => setConfirmDelete(false)}>
            Cancel
          </Button>
        </div>
      )}
    </div>
  )
}
