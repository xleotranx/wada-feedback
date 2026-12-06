import { describe, expect, it } from 'vitest'
import { plainText } from './text'

describe('plainText', () => {
  it('drops markdown syntax but keeps the words', () => {
    expect(plainText('**Shipped!** See [the docs](https://x.y) and `Settings`.\n\n- one\n- two')).toBe(
      'Shipped! See the docs and Settings. one two',
    )
  })
  it('removes code blocks and images', () => {
    expect(plainText('Before\n```\ncode\n```\n![shot](a.png) after')).toBe('Before after')
  })
})
