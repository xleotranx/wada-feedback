// Tiny fetch wrapper: JSON in/out, cookies included, errors as ApiError.
import { errorText, t } from '../i18n'

export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

type Params = Record<string, string | number | undefined>

// The embed iframe cannot receive the SameSite=Lax session cookie, so it sends
// a short-lived bearer token instead. Set by the embed after a popup sign-in.
let embedToken: string | null = null

export function setEmbedToken(token: string | null) {
  embedToken = token
}

function authHeaders(): Record<string, string> {
  return embedToken ? { Authorization: `Bearer ${embedToken}` } : {}
}

/** Fetches an attachment with the embed bearer token and returns a blob URL.
 *  <img> requests cannot carry the token, so the embed loads images this way. */
export async function fetchEmbedImage(url: string): Promise<string | null> {
  if (!embedToken) return null
  const res = await fetch(url, { credentials: 'same-origin', headers: authHeaders() })
  if (!res.ok) return null
  return URL.createObjectURL(await res.blob())
}

/** Reads a JSON body without throwing: a proxy's HTML error page is not JSON. */
async function readJson(res: Response): Promise<{ data: unknown; parsed: boolean }> {
  const text = await res.text().catch(() => '')
  if (!text) return { data: null, parsed: false }
  try {
    return { data: JSON.parse(text), parsed: true }
  } catch {
    return { data: null, parsed: false }
  }
}

function toApiError(res: Response, data: unknown): ApiError {
  const e = (data as { error?: { code?: string; message?: string } } | null)?.error
  const code = e?.code ?? 'unknown'
  // Codes are stable; translate them so errors follow the chosen language.
  return new ApiError(res.status, code, errorText(code, e?.message))
}

async function request<T>(method: string, path: string, body?: unknown, params?: Params): Promise<T> {
  let url = '/api' + path
  if (params) {
    const qs = new URLSearchParams()
    for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') qs.set(k, String(v))
    const s = qs.toString()
    if (s) url += '?' + s
  }
  let res: Response
  try {
    res = await fetch(url, {
      method,
      credentials: 'same-origin',
      // Every request declares JSON: the server's CSRF guard requires it on mutations.
      headers: { 'Content-Type': 'application/json', Accept: 'application/json', ...authHeaders() },
      body: method === 'GET' ? undefined : JSON.stringify(body ?? {}),
    })
  } catch {
    throw new ApiError(0, 'network', t('error.network'))
  }
  if (res.status === 204) return undefined as T
  const { data, parsed } = await readJson(res)
  if (!res.ok) throw toApiError(res, data)
  // A 200 with an empty or non-JSON body means a broken proxy, not an empty result.
  if (!parsed) throw new ApiError(res.status, 'invalid_response', t('error.unknown'))
  return data as T
}

async function uploadFile<T>(path: string, file: File): Promise<T> {
  const form = new FormData()
  form.append('file', file)
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'X-Requested-With': 'fetch', Accept: 'application/json', ...authHeaders() },
      body: form,
    })
  } catch {
    throw new ApiError(0, 'network', t('error.network'))
  }
  if (res.status === 204) return undefined as T
  const { data, parsed } = await readJson(res)
  if (!res.ok) throw toApiError(res, data)
  if (!parsed) throw new ApiError(res.status, 'invalid_response', t('error.unknown'))
  return data as T
}

export const api = {
  get: <T>(path: string, params?: Params) => request<T>('GET', path, undefined, params),
  post: <T>(path: string, body?: unknown) => request<T>('POST', path, body),
  put: <T>(path: string, body?: unknown) => request<T>('PUT', path, body),
  patch: <T>(path: string, body?: unknown) => request<T>('PATCH', path, body),
  del: <T>(path: string, body?: unknown) => request<T>('DELETE', path, body),
  upload: <T>(path: string, file: File) => uploadFile<T>(path, file),
}
