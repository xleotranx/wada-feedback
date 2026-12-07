// A vote clicked while signed out survives the sign-in round trip: the magic
// link opens a fresh page, so the intent is kept in localStorage, not memory.
const KEY = 'wf.pendingVote'
const TTL_MS = 30 * 60_000 // the sign-in link itself expires after 15 minutes

export function savePendingVote(postId: number) {
  try {
    localStorage.setItem(KEY, JSON.stringify({ postId, at: Date.now() }))
  } catch {
    // storage blocked: the user just votes again after signing in
  }
}

/** Returns the pending post id (and forgets it), or null when none or expired. */
export function takePendingVote(now = Date.now()): number | null {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return null
    localStorage.removeItem(KEY)
    const v = JSON.parse(raw) as { postId?: unknown; at?: unknown }
    if (typeof v.postId !== 'number' || typeof v.at !== 'number') return null
    return now - v.at <= TTL_MS ? v.postId : null
  } catch {
    return null
  }
}
