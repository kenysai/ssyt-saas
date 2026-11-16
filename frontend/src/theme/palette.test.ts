import { describe, expect, it } from 'vitest'
import palette from './palette'

// WCAG relative luminance → contrast ratio against white.
function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
  const channel = (c: number) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}
const onWhite = (hex: string) => 1.05 / (luminance(hex) + 0.05)

describe('palette', () => {
  // main is a fill colour and dark is a step on it; a page writes a number in the text shade.
  it.each(['primary', 'secondary', 'success', 'warning', 'error', 'info'] as const)(
    '%s has a text shade that clears AA on a white panel',
    (name) => {
      expect(onWhite(palette[name].text)).toBeGreaterThanOrEqual(4.5)
    },
  )
})
