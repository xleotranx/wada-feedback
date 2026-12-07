const KEY = 'wf.pendingVote', TTL_MS = 30 * 60_000

export function savePendingVote(postId: number) {
  try { localStorage.setItem(KEY, JSON.stringify({ postId, at: Date.now() })) } catch {}
}

export function takePendingVote(now = Date.now()): number | null {
  try {
    const raw = localStorage.getItem(KEY)
    if (!raw) return null
    localStorage.removeItem(KEY)
    const v = JSON.parse(raw) as { postId?: unknown; at?: unknown }
    return typeof v.postId === 'number' && typeof v.at === 'number' && now - v.at <= TTL_MS ? v.postId : null
  } catch { return null }
}
