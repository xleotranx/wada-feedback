import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import { ApiError } from './client'
import { refreshSessionOnUnauthorized } from './queries'

describe('refreshSessionOnUnauthorized', () => {
  it('refetches the cached user after a 401, but not for 401 from /me itself', () => {
    const qc = new QueryClient()
    const invalidate = vi.spyOn(qc, 'invalidateQueries').mockResolvedValue()

    refreshSessionOnUnauthorized(qc, new ApiError(403, 'forbidden', 'No'))
    expect(invalidate).not.toHaveBeenCalled()

    refreshSessionOnUnauthorized(qc, new ApiError(401, 'unauthorized', 'Sign in'))
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['me'] })

    invalidate.mockClear()
    refreshSessionOnUnauthorized(qc, new ApiError(401, 'unauthorized', 'Sign in'), ['me'])
    expect(invalidate).not.toHaveBeenCalled()
  })
})
