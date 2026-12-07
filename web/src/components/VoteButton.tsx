import { useQuery } from '@tanstack/react-query'
import { useLocation } from 'wouter'
import { meQuery, useVote } from '../api/queries'
import { isClosed, type Post } from '../api/types'
import { openEmbedSignIn } from '../embedAuth'
import { useT } from '../i18n'
import { savePendingVote } from '../pendingVote'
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
  const { data: me, isPending: mePending, isError: meError } = useQuery(meQuery)
  const t = useT()
  const vote = useVote()
  const [, navigate] = useLocation()
  const closed = isClosed(post.status, post.statusKind) || Boolean(post.mergedInto)
  const labeled = size === 'md' && showLabel

  function onClick() {
    if (closed) return
    if (!me?.user) {
      // A cross-site iframe cannot use the cookie, so sign in through the popup.
      if (window.self !== window.top) {
        openEmbedSignIn()
        return
      }
      const current = window.location.pathname + window.location.search
      savePendingVote(post.id)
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
      disabled={closed || vote.isPending || mePending || meError}
      aria-busy={vote.isPending || undefined}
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
