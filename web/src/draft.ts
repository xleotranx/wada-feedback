import type { Attachment } from './api/types'

export const DRAFT_KEY = 'wada_new_draft'
export const draftKey = (userID?: number) => (userID ? `${DRAFT_KEY}:${userID}` : DRAFT_KEY)

export interface Draft {
  title: string
  body: string
  categoryId: string
  submissionId?: string
  attachments?: Attachment[]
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
    const submissionId = typeof p.submissionId === 'string' ? p.submissionId : undefined
    const attachments = Array.isArray(p.attachments) ? p.attachments.filter((a) =>
      Number.isSafeInteger(a?.id) && a.id > 0 && typeof a.url === 'string' && a.url.startsWith(`/api/attachments/${a.id}?`),
    ).slice(0, 3) : undefined
    return title || body || categoryId || attachments?.length ? { title, body, categoryId, submissionId, attachments } : null
  } catch {
    return null
  }
}

export function saveDraft(key: string, d: Draft): boolean {
  try {
    if (!d.title && !d.body && !d.categoryId && !d.attachments?.length) localStorage.removeItem(key)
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
