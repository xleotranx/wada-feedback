import { setEmbedToken } from './api/client'

const TOKEN_KEY = 'wada_embed_token'
interface SavedToken { token?: unknown; expiresAt?: unknown }

export function openEmbedSignIn() { window.open('/embed-auth', 'wada-embed-auth', 'popup=yes,width=460,height=640') }

export function restoreEmbedToken() {
  try {
    const raw = sessionStorage.getItem(TOKEN_KEY)
    if (!raw) return
    const saved = JSON.parse(raw) as SavedToken
    if (typeof saved.token !== 'string' || (typeof saved.expiresAt === 'number' && saved.expiresAt * 1000 <= Date.now())) {
      sessionStorage.removeItem(TOKEN_KEY)
      return
    }
    setEmbedToken(saved.token)
  } catch {}
}

export function saveEmbedToken(token: string, expiresAt?: number) {
  setEmbedToken(token)
  try { sessionStorage.setItem(TOKEN_KEY, JSON.stringify({ token, expiresAt })) } catch {}
}
