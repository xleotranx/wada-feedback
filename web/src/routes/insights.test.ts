import { describe, expect, it } from 'vitest'
import { niceMax } from './insights'

describe('niceMax', () => {
  it('rounds up to a value whose half is a whole number', () => {
    expect(niceMax(0)).toBe(4)
    expect(niceMax(3)).toBe(4)
    expect(niceMax(7)).toBe(8)
    expect(niceMax(25)).toBe(40)
    expect(niceMax(130)).toBe(200)
    for (const n of [5, 9, 11, 19, 21, 99, 101, 999]) {
      const top = niceMax(n)
      expect(top).toBeGreaterThanOrEqual(n)
      expect(Number.isInteger(top / 2)).toBe(true)
    }
  })
})
