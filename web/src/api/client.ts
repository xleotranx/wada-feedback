import { errorText, t } from '../i18n'

export class ApiError extends Error {
  status: number; code: string
  constructor(status: number, code: string, message: string) { super(message); this.status = status; this.code = code }
}

type Params = Record<string, string | number | undefined>
let embedToken: string | null = null
export const setEmbedToken = (token: string | null) => { embedToken = token }
const authHeaders = (): Record<string, string> => (embedToken ? { Authorization: `Bearer ${embedToken}` } : {})

export async function fetchEmbedImage(url: string): Promise<string | null> {
  if (!embedToken) return null
  const res = await fetch(url, { credentials: 'same-origin', headers: authHeaders() })
  return res.ok ? URL.createObjectURL(await res.blob()) : null
}

async function call<T>(path: string, init: RequestInit): Promise<T> {
  let res: Response
  try { res = await fetch('/api' + path, { credentials: 'same-origin', ...init }) }
  catch { throw new ApiError(0, 'network', t('error.network')) }
  if (res.status === 204) return undefined as T
  const text = await res.text().catch(() => '')
  let data: unknown = null, parsed = false
  if (text) try { data = JSON.parse(text); parsed = true } catch {}
  if (!res.ok) {
    const e = (data as { error?: { code?: string; message?: string } } | null)?.error
    const code = e?.code ?? 'unknown'
    throw new ApiError(res.status, code, errorText(code, e?.message))
  }
  if (!parsed) throw new ApiError(res.status, 'invalid_response', t('error.unknown'))
  return data as T
}

function request<T>(method: string, path: string, body?: unknown, params?: Params): Promise<T> {
  if (params) {
    const qs = new URLSearchParams()
    for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') qs.set(k, String(v))
    const s = qs.toString()
    if (s) path += '?' + s
  }
  return call<T>(path, {
    method, headers: { 'Content-Type': 'application/json', Accept: 'application/json', ...authHeaders() },
    body: method === 'GET' ? undefined : JSON.stringify(body ?? {}),
  })
}

export const api = {
  get: <T>(path: string, params?: Params) => request<T>('GET', path, undefined, params),
  post: <T>(path: string, body?: unknown) => request<T>('POST', path, body),
  put: <T>(path: string, body?: unknown) => request<T>('PUT', path, body),
  patch: <T>(path: string, body?: unknown) => request<T>('PATCH', path, body),
  del: <T>(path: string, body?: unknown) => request<T>('DELETE', path, body),
  upload: <T>(path: string, file: File) => {
    const body = new FormData(); body.append('file', file)
    return call<T>(path, { method: 'POST', headers: { 'X-Requested-With': 'fetch', Accept: 'application/json', ...authHeaders() }, body })
  },
}
