import { useQuery } from '@tanstack/react-query'
import { useLocation } from 'wouter'
import { meQuery, useVote } from '../api/queries'
import { isClosed, type Post } from '../api/types'
import { openEmbedSignIn } from '../embedAuth'
import { useT } from '../i18n'
import { savePendingVote } from '../pendingVote'
import { buildUrl } from '../router'
import { TriangleUpIcon } from './Icons'
import { openSignInModal } from './SignInModal'
import { toast } from './Toast'
import s from './VoteButton.module.css'

export function VoteButton({ post, size = 'md', showLabel = true }: {
  post: Pick<Post, 'id' | 'title' | 'votes' | 'voted' | 'status' | 'statusKind' | 'mergedInto'>; size?: 'md' | 'sm'; showLabel?: boolean
}) {
  const { data: me, isPending: mePending, isError: meError } = useQuery(meQuery)
  const t = useT(), vote = useVote(), [, navigate] = useLocation()
  const closed = isClosed(post.status, post.statusKind) || Boolean(post.mergedInto)
  const labeled = size === 'md' && showLabel

  function onClick() {
    if (closed) return
    if (!me?.user) {
      savePendingVote(post.id)
      if (window.self !== window.top) { openEmbedSignIn(); return }
      const redirect = window.location.pathname + window.location.search
      const opened = openSignInModal({ intent: 'vote', redirect })
      if (!opened) navigate(buildUrl('/signin', { redirect, intent: 'vote' }))
      return
    }
    vote.mutate(post.id, { onError: (e) => toast.error(e.message) })
  }

  return (
    <button type="button" onClick={onClick} disabled={closed || vote.isPending || mePending || meError}
      className={[s.vote, size === 'sm' && s.sm, size === 'md' && !labeled && s.compact, post.voted && s.voted].filter(Boolean).join(' ')}
      aria-busy={vote.isPending || undefined} aria-pressed={post.voted}
      aria-label={closed ? t('vote.labelClosed', { title: post.title, n: post.votes }) : t(post.voted ? 'vote.labelRemove' : 'vote.labelAdd', { title: post.title, n: post.votes })}
      title={closed ? t('vote.titleClosed') : post.voted ? t('vote.titleRemove') : t('vote.titleAdd')}>
      <TriangleUpIcon size={size === 'sm' ? 11 : 12} className={s.arrow} />
      <span className={s.count}>{post.votes}</span>
      {labeled && <span className={s.label}>{closed ? t('vote.closed') : post.voted ? t('vote.voted') : t('vote.vote')}</span>}
    </button>
  )
}
