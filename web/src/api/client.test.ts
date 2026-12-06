import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, setEmbedToken } from './client'
import { setLang, t } from '../i18n'

function stubFetch(response: Response | (() => Promise<Response>)) {
  const fetchMock = vi.fn(
    typeof response === 'function' ? response : async () => response,
  )
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

describe('api client', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    setLang('en')
  })

  it('returns no content as undefined and encodes query parameters', async () => {
    const fetchMock = stubFetch(new Response(undefined, { status: 204 }))
    await expect(api.del<void>('/comments/1')).resolves.toBeUndefined()
    expect(fetchMock).toHaveBeenCalledWith('/api/comments/1', expect.objectContaining({ method: 'DELETE' }))

    const postsFetch = stubFetch(new Response(JSON.stringify({ posts: [] }), { status: 200 }))
    await api.get('/posts', { q: 'a&b c', sort: undefined, empty: '' })
    expect(postsFetch).toHaveBeenCalledWith('/api/posts?q=a%26b+c', expect.anything())
  })

  it('rejects a successful response that is not JSON instead of returning null', async () => {
    stubFetch(new Response('<html>proxy error</html>', { status: 200 }))
    await expect(api.get('/me')).rejects.toMatchObject({
      status: 200,
      code: 'invalid_response',
      message: t('error.unknown'),
    })
  })

  it('keeps the status and translated code from an API error body', async () => {
    stubFetch(
      new Response(JSON.stringify({ error: { code: 'post_closed', message: 'Voting is closed.' } }), {
        status: 409,
      }),
    )
    const error = await api.post('/posts/1/vote').catch((e: unknown) => e)
    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 409, code: 'post_closed', message: t('error.post_closed') })
  })

  it('falls back to the generic message for a non-JSON error page', async () => {
    stubFetch(new Response('Bad Gateway', { status: 502 }))
    await expect(api.get('/me')).rejects.toMatchObject({
      status: 502,
      code: 'unknown',
      message: t('error.unknown'),
    })
  })

  it('reports a failed fetch as a network error', async () => {
    stubFetch(() => Promise.reject(new TypeError('Failed to fetch')))
    await expect(api.get('/me')).rejects.toMatchObject({
      status: 0,
      code: 'network',
      message: t('error.network'),
    })
  })

  it('sends the embed bearer token when one is set', async () => {
    let init: RequestInit | undefined
    vi.stubGlobal(
      'fetch',
      vi.fn(async (_url: string, opts?: RequestInit) => {
        init = opts
        return new Response(JSON.stringify({ user: null }), { status: 200 })
      }),
    )
    setEmbedToken('embed-token')
    try {
      await api.get('/me')
      expect((init?.headers as Record<string, string>).Authorization).toBe('Bearer embed-token')
    } finally {
      setEmbedToken(null)
    }
  })
})
