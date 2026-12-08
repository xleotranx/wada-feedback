import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { meQuery, postQuery, useVote } from '../api/queries'
import { isClosed } from '../api/types'
import { useT } from '../i18n'
import { takePendingVote } from '../pendingVote'
import { toast } from './Toast'

export function PendingVote() {
  const t = useT(), qc = useQueryClient(), { data: me } = useQuery(meQuery), vote = useVote(), done = useRef(false)
  const signedIn = Boolean(me?.user)
  useEffect(() => {
    if (!signedIn) { done.current = false; return }
    if (done.current) return
    done.current = true
    const id = takePendingVote()
    if (id === null) return
    qc.fetchQuery({ ...postQuery(id), staleTime: 0 }).then((post) => {
      if (post.voted || isClosed(post.status, post.statusKind) || post.mergedInto) return
      vote.mutate(post.id, { onSuccess: () => toast.info(t('vote.pendingDone', { title: post.title })), onError: (e) => toast.error(e.message) })
    }).catch(() => {})
  }, [signedIn, qc, vote, t])
  return null
}
