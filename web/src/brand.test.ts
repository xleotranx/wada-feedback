import { describe, expect, it } from 'vitest'
import { accentTokens, brandCss, contrast, parseHex } from './brand'

const LIGHT_BG = parseHex('#fafafa')!
const DARK_BG = parseHex('#0b0c0e')!

describe('accentTokens', () => {
  it('keeps the built-in indigo as is in light mode', () => {
    expect(accentTokens('#4f46e5', 'light')?.accent).toBe('#4f46e5')
  })

  it('makes any colour readable as link text in both themes', () => {
    for (const hex of ['#ffeb3b', '#00ff00', '#0ea5e9', '#111111', '#ff00aa', '#ffffff']) {
      const light = accentTokens(hex, 'light')!
      const dark = accentTokens(hex, 'dark')!
      expect(contrast(parseHex(light.accent)!, LIGHT_BG)).toBeGreaterThanOrEqual(4.5)
      expect(contrast(parseHex(dark.accent)!, DARK_BG)).toBeGreaterThanOrEqual(4.5)
      // Button text on the accent fill is readable too.
      expect(contrast(parseHex(light.contrast)!, parseHex(light.accent)!)).toBeGreaterThanOrEqual(4.5)
      expect(contrast(parseHex(dark.contrast)!, parseHex(dark.accent)!)).toBeGreaterThanOrEqual(4.5)
    }
  })

  it('ignores anything that is not #rrggbb', () => {
    expect(accentTokens('red', 'light')).toBeNull()
    expect(brandCss('url(x)')).toBe('')
    expect(brandCss(undefined)).toBe('')
  })
})
