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
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: method === 'GET' ? undefined : JSON.stringify(body ?? {}),
    })
  } catch {
    throw new ApiError(0, 'network', t('error.network'))
  }
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    const e = data?.error
    const code = e?.code ?? 'unknown'
    // Codes are stable; translate them so errors follow the chosen language.
    throw new ApiError(res.status, code, errorText(code, e?.message))
  }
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
      headers: { 'X-Requested-With': 'fetch', Accept: 'application/json' },
      body: form,
    })
  } catch {
    throw new ApiError(0, 'network', t('error.network'))
  }
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    const e = data?.error
    const code = e?.code ?? 'unknown'
    throw new ApiError(res.status, code, errorText(code, e?.message))
  }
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
