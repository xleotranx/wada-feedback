// Workspace branding: turn one accent colour into the light and dark accent
// tokens, nudged until links and buttons stay readable.

type RGB = [number, number, number]

const LIGHT_BG: RGB = [250, 250, 250] // --bg (light)
const DARK_BG: RGB = [11, 12, 14] // --bg (dark)
const WHITE: RGB = [255, 255, 255]
const NEAR_BLACK: RGB = [11, 12, 20]

export function parseHex(hex: string): RGB | null {
  const m = /^#([0-9a-f]{6})$/i.exec(hex.trim())
  if (!m?.[1]) return null
  const n = parseInt(m[1], 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}

export function toHex([r, g, b]: RGB): string {
  return '#' + [r, g, b].map((v) => Math.round(v).toString(16).padStart(2, '0')).join('')
}

function luminance([r, g, b]: RGB): number {
  const lin = (v: number) => {
    const c = v / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b)
}

export function contrast(a: RGB, b: RGB): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number]
  return (hi + 0.05) / (lo + 0.05)
}

function mix(a: RGB, b: RGB, t: number): RGB {
  return [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t, a[2] + (b[2] - a[2]) * t]
}

/** Move c toward target until it reaches ratio against bg (or becomes target). */
function readableOn(c: RGB, bg: RGB, target: RGB, ratio = 4.5): RGB {
  for (let t = 0; t <= 1.0001; t += 0.05) {
    const next = mix(c, target, t)
    if (contrast(next, bg) >= ratio) return next
  }
  return target
}

const rgba = ([r, g, b]: RGB, a: number) => `rgba(${Math.round(r)}, ${Math.round(g)}, ${Math.round(b)}, ${a})`

export interface AccentTokens {
  accent: string
  hover: string
  contrast: string
  soft: string
  border: string
}

/** The five accent tokens for one theme, derived from the workspace colour. */
export function accentTokens(hex: string, mode: 'light' | 'dark'): AccentTokens | null {
  const base = parseHex(hex)
  if (!base) return null
  if (mode === 'light') {
    const accent = readableOn(base, LIGHT_BG, [0, 0, 0])
    const text = contrast(WHITE, accent) >= contrast(NEAR_BLACK, accent) ? WHITE : NEAR_BLACK
    return {
      accent: toHex(accent),
      hover: toHex(mix(accent, [0, 0, 0], 0.15)),
      contrast: toHex(text),
      soft: toHex(mix(accent, WHITE, 0.9)),
      border: rgba(accent, 0.28),
    }
  }
  const accent = readableOn(base, DARK_BG, WHITE)
  const text = contrast(NEAR_BLACK, accent) >= contrast(WHITE, accent) ? NEAR_BLACK : WHITE
  return {
    accent: toHex(accent),
    hover: toHex(mix(accent, WHITE, 0.25)),
    contrast: toHex(text),
    soft: rgba(accent, 0.14),
    border: rgba(accent, 0.32),
  }
}

function block(tk: AccentTokens): string {
  return `--accent: ${tk.accent}; --accent-hover: ${tk.hover}; --accent-contrast: ${tk.contrast}; --accent-soft: ${tk.soft}; --accent-border: ${tk.border};`
}

/** CSS that overrides the accent tokens with the same selectors the theme uses. */
export function brandCss(hex: string | undefined): string {
  if (!hex) return ''
  const light = accentTokens(hex, 'light')
  const dark = accentTokens(hex, 'dark')
  if (!light || !dark) return ''
  return (
    `:root { ${block(light)} }\n` +
    `:root[data-theme='dark'] { ${block(dark)} }\n` +
    `@media (prefers-color-scheme: dark) { :root:not([data-theme='light']) { ${block(dark)} } }\n`
  )
}

const STYLE_ID = 'wf-brand'

/** Apply (or clear) the workspace accent. Safe to call on every render. */
export function applyBrand(hex: string | undefined): void {
  if (typeof document === 'undefined') return
  const css = brandCss(hex)
  let el = document.getElementById(STYLE_ID) as HTMLStyleElement | null
  if (!css) {
    el?.remove()
    return
  }
  if (!el) {
    el = document.createElement('style')
    el.id = STYLE_ID
    document.head.appendChild(el)
  }
  if (el.textContent !== css) el.textContent = css
}
