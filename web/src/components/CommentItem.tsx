import type { Comment } from '../api/types'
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
  return (
    <div className={s.item}>
      <div className={s.head}>
        <div>
          <span className={s.author}>{comment.author.name}</span>
          {comment.author.isAdmin && <span className={s.team}>Team</span>}
          <span> · {timeAgo(comment.createdAt)}</span>
        </div>
        {canDelete && (
          <Button variant="ghost" size="sm" onClick={onDelete} aria-label="Delete comment">
            Delete
          </Button>
        )}
      </div>
      <p className={`${s.body} prose prewrap`}>
        <Linkify text={comment.body} />
      </p>
    </div>
  )
}
