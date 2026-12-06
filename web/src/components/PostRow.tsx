import { useQueryClient } from '@tanstack/react-query'
import { Link } from 'wouter'
import { commentsQuery, postQuery } from '../api/queries'
import type { Post } from '../api/types'
import { useT } from '../i18n'
import { Avatar } from './Avatar'
import { CommentIcon } from './Icons'
import { StatusBadge } from './StatusBadge'
import { VoteButton } from './VoteButton'
import { postParam, timeAgo } from './text'
import s from './PostRow.module.css'

export function PostRow({ post }: { post: Post }) {
  const t = useT()
  const qc = useQueryClient()
  const prefetch = () => {
    void qc.prefetchQuery(postQuery(post.id))
    void qc.prefetchInfiniteQuery(commentsQuery(post.id))
  }

  return (
    <article className={s.row}>
      <VoteButton post={post} showLabel={false} />
      <div className={s.body}>
        <Link href={`/p/${postParam(post)}`} className={s.title} onMouseEnter={prefetch} onFocus={prefetch}>
          {post.title}
        </Link>
        <div className={s.meta}>
          <StatusBadge status={post.status} name={post.statusName} kind={post.statusKind} />
          {post.category && <span className={s.category}>{post.category.name}</span>}
          <span className={s.byline}>
            <span className={s.authorWrap}>
              <Avatar name={post.author.name} size="sm" isAdmin={post.author.isAdmin} />
              <span className={s.authorName}>{post.author.name}</span>
            </span>
            <span className={s.dot} aria-hidden="true">
              ·
            </span>
            <span>{timeAgo(post.createdAt)}</span>
          </span>
        </div>
      </div>
      {post.comments > 0 && (
        <Link
          href={`/p/${postParam(post)}`}
          className={s.commentCount}
          onMouseEnter={prefetch}
          onFocus={prefetch}
          aria-label={t(post.comments === 1 ? 'comments.one' : 'comments.other', { n: post.comments })}
        >
          <CommentIcon size={14} />
          <span>{post.comments}</span>
        </Link>
      )}
    </article>
  )
}
