import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { meQuery, postQuery, useVote } from '../api/queries'
import { isClosed } from '../api/types'
import { useT } from '../i18n'
import { takePendingVote } from '../pendingVote'
import { toast } from './Toast'

/** Casts the vote a visitor clicked before signing in, once they are signed in. */
export function PendingVote() {
  const t = useT()
  const qc = useQueryClient()
  const { data: me } = useQuery(meQuery)
  const vote = useVote()
  const done = useRef(false)
  const signedIn = Boolean(me?.user)

  useEffect(() => {
    if (!signedIn || done.current) return
    done.current = true
    const id = takePendingVote()
    if (id === null) return
    qc.fetchQuery(postQuery(id))
      .then((post) => {
        // The vote endpoint toggles, so never "vote" on an idea already voted for.
        if (post.voted || isClosed(post.status, post.statusKind) || post.mergedInto) return
        vote.mutate(post.id, {
          onSuccess: () => toast.info(t('vote.pendingDone', { title: post.title })),
          onError: (e) => toast.error(e.message),
        })
      })
      .catch(() => {})
  }, [signedIn, qc, vote, t])

  return null
}
