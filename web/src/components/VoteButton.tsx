import { useQuery } from '@tanstack/react-query'
import { useLocation, useSearch } from 'wouter'
import { meQuery, useVote } from '../api/queries'
import { isClosed, type Post } from '../api/types'
import { useT } from '../i18n'
import { buildUrl } from '../router'
import { TriangleUpIcon } from './Icons'
import { toast } from './Toast'
import s from './VoteButton.module.css'

export function VoteButton({
  post,
  size = 'md',
  showLabel = true,
}: {
  post: Pick<Post, 'id' | 'title' | 'votes' | 'voted' | 'status' | 'statusKind' | 'mergedInto'>
  size?: 'md' | 'sm'
  /** Row lists show the arrow and count only; the label would repeat on every line. */
  showLabel?: boolean
}) {
  const { data: me } = useQuery(meQuery)
  const t = useT()
  const vote = useVote()
  const [location, navigate] = useLocation()
  const search = useSearch()
  const closed = isClosed(post.status, post.statusKind) || Boolean(post.mergedInto)
  const labeled = size === 'md' && showLabel

  function onClick() {
    if (closed) return
    if (!me?.user) {
      const current = search ? `${location}?${search}` : location
      navigate(buildUrl('/signin', { redirect: current, intent: 'vote' }))
      return
    }
    vote.mutate(post.id, { onError: (e) => toast.error(e.message) })
  }

  return (
    <button
      type="button"
      className={[
        s.vote,
        size === 'sm' && s.sm,
        size === 'md' && !labeled && s.compact,
        post.voted && s.voted,
      ]
        .filter(Boolean)
        .join(' ')}
      onClick={onClick}
      disabled={closed}
      aria-pressed={post.voted}
      aria-label={
        closed
          ? t('vote.labelClosed', { title: post.title, n: post.votes })
          : t(post.voted ? 'vote.labelRemove' : 'vote.labelAdd', { title: post.title, n: post.votes })
      }
      title={
        closed
          ? t('vote.titleClosed')
          : post.voted
            ? t('vote.titleRemove')
            : t('vote.titleAdd')
      }
    >
      <TriangleUpIcon size={size === 'sm' ? 11 : 12} className={s.arrow} />
      <span className={s.count}>{post.votes}</span>
      {labeled && (
        <span className={s.label}>{closed ? t('vote.closed') : post.voted ? t('vote.voted') : t('vote.vote')}</span>
      )}
    </button>
  )
}
