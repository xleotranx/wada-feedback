import { useQueryClient } from '@tanstack/react-query'
import { Link } from 'wouter'
import { commentsQuery, postQuery } from '../api/queries'
import type { Post } from '../api/types'
import { StatusBadge } from './StatusBadge'
import { VoteButton } from './VoteButton'
import { postParam } from './text'
import s from './PostRow.module.css'

export function PostRow({ post }: { post: Post }) {
  const qc = useQueryClient()
  const prefetch = () => {
    void qc.prefetchQuery(postQuery(post.id))
    void qc.prefetchQuery(commentsQuery(post.id))
  }

  return (
    <article className={s.row}>
      <VoteButton post={post} />
      <div className={s.body}>
        <Link href={`/p/${postParam(post)}`} className={s.title} onMouseEnter={prefetch} onFocus={prefetch}>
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
