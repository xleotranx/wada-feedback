import { describe, expect, it } from 'vitest'
import { toggleVoted } from './api/queries'
import { safeRedirect } from './router'
import { parsePostId } from './routes/p.$postId'
import { validateBoardSearch } from './routes/index'

// Small deterministic generator: the same seed always produces the same cases.
function rng(seed: number) {
  let state = seed >>> 0
  return () => {
    state = (state * 1664525 + 1013904223) >>> 0
    return state / 0x100000000
  }
}

const chars = ['/', '\\', 'a', 'Z', '0', ':', '.', '?', '#', ' ', '\n', '\t', '\r', '-', '_']
function randomString(next: () => number, max: number): string {
  const n = Math.floor(next() * max)
  let out = ''
  for (let i = 0; i < n; i++) out += chars[Math.floor(next() * chars.length)]
  return out
}

describe('safeRedirect properties', () => {
  it('never returns an external, scheme-relative, or API path, and is idempotent', () => {
    const next = rng(1)
    for (let i = 0; i < 1500; i++) {
      const input = randomString(next, 30)
      const out = safeRedirect(input)
      if (out !== undefined) {
        expect(out.startsWith('/')).toBe(true)
        expect(out.startsWith('//')).toBe(false)
        expect(out.startsWith('/\\')).toBe(false)
        expect(out.includes('\\')).toBe(false)
        expect(out.startsWith('/api/')).toBe(false)
        expect(out).not.toMatch(/[\u0000-\u001f\u007f]/)
        expect(safeRedirect(out)).toBe(out)
      }
    }
  })
})

describe('vote math properties', () => {
  it('is an involution and never changes the sign of the count', () => {
    const next = rng(2)
    for (let i = 0; i < 1000; i++) {
      const start = {
        voted: next() < 0.5,
        votes: Math.floor(next() * 1_000_000),
      }
      const once = toggleVoted(start)
      expect(toggleVoted(once)).toEqual(start)
      expect(once.votes).toBe(start.votes + (start.voted ? -1 : 1))
      expect(once.votes).toBeGreaterThanOrEqual(0)
    }
  })
})

describe('parsePostId properties', () => {
  it('reads the numeric prefix and rejects non-positive or malformed ids', () => {
    const next = rng(3)
    for (let i = 0; i < 1000; i++) {
      const id = 1 + Math.floor(next() * 1_000_000)
      expect(parsePostId(`${id}`)).toBe(id)
      expect(parsePostId(`${id}-anything-${randomString(next, 12)}`)).toBe(id)
    }
    for (const bad of ['0', '-1', 'abc', '']) {
      expect(() => parsePostId(bad)).toThrow()
    }
  })
})

describe('validateBoardSearch properties', () => {
  it('only lets known sort/stage values and non-empty status/category/query through', () => {
    const next = rng(4)
    const sorts = ['top', 'new', 'bogus', '', 'TOP']
    const statuses = ['open', 'next-quarter', 'bogus', '  ', '']
    const kinds = ['open', 'planned', 'in_progress', 'done', 'declined', 'bogus', '']
    for (let i = 0; i < 1000; i++) {
      const input = {
        sort: sorts[Math.floor(next() * sorts.length)],
        status: statuses[Math.floor(next() * statuses.length)],
        statusKind: kinds[Math.floor(next() * kinds.length)],
        category: randomString(next, 8),
        q: `  ${randomString(next, 20)}  `,
      }
      const out = validateBoardSearch(input)
      if (out.sort !== undefined) expect(['top', 'new']).toContain(out.sort)
      if (out.status !== undefined) expect(out.status.trim().length).toBeGreaterThan(0)
      if (out.statusKind !== undefined)
        expect(['open', 'planned', 'in_progress', 'done', 'declined']).toContain(out.statusKind)
      if (out.category !== undefined) expect(out.category.length).toBeGreaterThan(0)
      if (out.q !== undefined) {
        expect(out.q).toBe(out.q.trim())
        expect(out.q.length).toBeGreaterThan(0)
      }
    }
  })
})
