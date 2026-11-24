import { useQuery } from '@tanstack/react-query'
import { useLocation, useSearch } from 'wouter'
import { meQuery, useVote } from '../api/queries'
import { isClosed, type Post } from '../api/types'
import { buildUrl } from '../router'
import { ChevronUpIcon } from './Icons'
import { toast } from './Toast'
import s from './VoteButton.module.css'

export function VoteButton({
  post,
  size = 'md',
}: {
  post: Pick<Post, 'id' | 'title' | 'votes' | 'voted' | 'status'>
  size?: 'md' | 'sm'
}) {
  const { data: me } = useQuery(meQuery)
  const vote = useVote()
  const [location, navigate] = useLocation()
  const search = useSearch()
  const closed = isClosed(post.status)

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
      className={[s.vote, size === 'sm' && s.sm, post.voted && s.voted].filter(Boolean).join(' ')}
      onClick={onClick}
      disabled={closed}
      aria-pressed={post.voted}
      aria-label={`${post.voted ? 'Remove vote from' : 'Vote for'} ${post.title} (${post.votes})`}
      title={closed ? 'Voting is closed for this idea' : post.voted ? 'Click to remove your vote' : 'Vote for this idea'}
    >
      <ChevronUpIcon size={size === 'sm' ? 13 : 15} className={s.arrow} />
      <span className={s.count}>{post.votes}</span>
    </button>
  )
}
