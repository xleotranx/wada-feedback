import { beforeEach, describe, expect, it } from 'vitest'
import { savePendingVote, takePendingVote } from './pendingVote'

describe('pendingVote', () => {
  beforeEach(() => localStorage.clear())

  it('returns the saved post once', () => {
    savePendingVote(7)
    expect(takePendingVote()).toBe(7)
    expect(takePendingVote()).toBeNull()
  })

  it('drops an expired intent', () => {
    savePendingVote(7)
    expect(takePendingVote(Date.now() + 31 * 60_000)).toBeNull()
  })

  it('ignores garbage', () => {
    localStorage.setItem('wf.pendingVote', '{nope')
    expect(takePendingVote()).toBeNull()
  })
})
