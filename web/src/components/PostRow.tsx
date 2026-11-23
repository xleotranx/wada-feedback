import { Link } from '@tanstack/react-router'
import type { Post } from '../api/types'
import { StatusBadge } from './StatusBadge'
import { VoteButton } from './VoteButton'
import { postParam } from './text'
import s from './PostRow.module.css'

export function PostRow({ post }: { post: Post }) {
  return (
    <article className={s.row}>
      <VoteButton post={post} />
      <div className={s.body}>
        <Link to="/p/$postId" params={{ postId: postParam(post) }} className={s.title}>
          {post.title}
        </Link>
        <div className={s.meta}>
          <StatusBadge status={post.status} />
          {post.comments > 0 && (
            <>
              <span className={s.dot} aria-hidden="true">
                ·
              </span>
              <span>{post.comments === 1 ? '1 comment' : `${post.comments} comments`}</span>
            </>
          )}
        </div>
      </div>
    </article>
  )
}
