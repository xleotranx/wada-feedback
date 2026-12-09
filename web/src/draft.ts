export const DRAFT_KEY = 'wada_new_draft'
export const draftKey = (userID?: number) => (userID ? `${DRAFT_KEY}:${userID}` : DRAFT_KEY)

export interface Draft {
  title: string
  body: string
  categoryId: string
}

export function loadDraft(key: string): Draft | null {
  try {
    const raw = localStorage.getItem(key)
    if (!raw) return null
    const p = JSON.parse(raw) as Partial<Draft>
    if (typeof p.title !== 'string' && typeof p.body !== 'string') return null
    const title = typeof p.title === 'string' ? p.title : ''
    const body = typeof p.body === 'string' ? p.body : ''
    const categoryId = typeof p.categoryId === 'string' ? p.categoryId : ''
    return title || body || categoryId ? { title, body, categoryId } : null
  } catch {
    return null
  }
}

export function saveDraft(key: string, d: Draft): boolean {
  try {
    if (!d.title && !d.body && !d.categoryId) localStorage.removeItem(key)
    else localStorage.setItem(key, JSON.stringify(d))
    return true
  } catch {
    return false
  }
}

export function clearDraft(key: string) {
  try {
    localStorage.removeItem(key)
  } catch {}
}
