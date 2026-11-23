import { useQuery } from '@tanstack/react-query'
import { useLocation, useNavigate } from '@tanstack/react-router'
import { meQuery, useVote } from '../api/queries'
import { isClosed, type Post } from '../api/types'
import { toast } from './Toast'
import s from './VoteButton.module.css'

export function VoteButton({ post }: { post: Pick<Post, 'id' | 'title' | 'votes' | 'voted' | 'status'> }) {
  const { data: me } = useQuery(meQuery)
  const vote = useVote()
  const navigate = useNavigate()
  const location = useLocation()
  const closed = isClosed(post.status)

  function onClick() {
    if (closed) return
    if (!me?.user) {
      navigate({ to: '/signin', search: { redirect: location.href } })
      return
    }
    vote.mutate(post.id, { onError: (e) => toast.error(e.message) })
  }

  return (
    <button
      type="button"
      className={`${s.vote} ${post.voted ? s.voted : ''}`}
      onClick={onClick}
      disabled={closed}
      aria-pressed={post.voted}
      aria-label={`${post.voted ? 'Remove vote from' : 'Vote for'} ${post.title} (${post.votes})`}
      title={closed ? 'Voting is closed for this idea' : post.voted ? 'Click to remove your vote' : 'Vote for this idea'}
    >
      <span className={s.arrow} aria-hidden="true">▲</span>
      <span>{post.votes}</span>
    </button>
  )
}
