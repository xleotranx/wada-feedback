// Auth bridge for the embeddable widget. A cross-site iframe never receives
// the board's SameSite=Lax session cookie, so a top-level popup signs in and
// hands the iframe a short-lived bearer token.
import { setEmbedToken } from './api/client'

const TOKEN_KEY = 'wada_embed_token'

interface SavedToken {
  token?: unknown
  expiresAt?: unknown
}

/** Opens the top-level sign-in popup. Must be called from a click. */
export function openEmbedSignIn() {
  window.open('/embed-auth', 'wada-embed-auth', 'popup=yes,width=460,height=640')
}

/** Restores the token a previous popup sign-in left for this iframe. */
export function restoreEmbedToken() {
  try {
    const raw = sessionStorage.getItem(TOKEN_KEY)
    if (!raw) return
    const saved = JSON.parse(raw) as SavedToken
    if (
      typeof saved.token !== 'string' ||
      (typeof saved.expiresAt === 'number' && saved.expiresAt * 1000 <= Date.now())
    ) {
      sessionStorage.removeItem(TOKEN_KEY)
      return
    }
    setEmbedToken(saved.token)
  } catch {
    // Storage can be unavailable in a third-party frame; the popup still works.
  }
}

export function saveEmbedToken(token: string, expiresAt?: number) {
  setEmbedToken(token)
  try {
    sessionStorage.setItem(TOKEN_KEY, JSON.stringify({ token, expiresAt }))
  } catch {
    // The token still works for this page load.
  }
}
