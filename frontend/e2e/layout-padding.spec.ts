import { expect, test, type Page } from '@playwright/test'

// The white panel of the layout is the only place that pads the page (16px, 12px on a phone). Every page must start
// exactly that far from the panel's edge: a page that adds a padding of its own (or none at all) shows up here.
const PAGES = [
  '/',
  '/employees',
  '/departments',
  '/projects',
  '/allocation',
  '/hr/overview',
  '/hr/candidates',
  '/hr/settings',
  '/assets/report',
  '/tools',
  '/tools/invoice',
  '/reports/employee-allocation',
  '/system-settings',
  '/settings',
]

// The routes are code-split: under load a chunk can take several seconds to arrive, and the suspence fallback is a
// progressbar. That is what this waits out; it is not a claim about the padding.
const LOADED = { timeout: 30_000 }

async function offsets(page: Page) {
  await expect(page.getByRole('progressbar')).toHaveCount(0, LOADED)
  return page.evaluate(() => {
    const panel = document.querySelector('main > div') as HTMLElement
    const first = panel.firstElementChild as HTMLElement
    const p = panel.getBoundingClientRect()
    const c = first.getBoundingClientRect()
    return { left: c.left - p.left, top: c.top - p.top, padding: getComputedStyle(panel).paddingLeft }
  })
}

test.describe('page padding', () => {
  test.setTimeout(180_000)
  for (const [name, width, gutter] of [['desktop', 1440, 16], ['phone', 500, 12]] as const) {
    test(`every page starts ${gutter}px inside the panel on a ${name} (${width}px wide)`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 })
      const wrong: string[] = []
      for (const url of PAGES) {
        await page.goto(url)
        const o = await offsets(page)
        expect(o.padding, 'the panel sets the padding').toBe(`${gutter}px`)
        if (o.left !== gutter || o.top !== gutter) wrong.push(`${url}: ${o.left}px from the left, ${o.top}px from the top`)
      }
      expect(wrong, 'pages that do not start at the panel padding').toEqual([])
    })
  }

  test('shrunk filter labels are not clipped by the toolbar scroll container', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/allocation')
    await expect(page.getByRole('progressbar')).toHaveCount(0, LOADED)

    // The filter strip scrolls sideways, and an `overflow-x: auto` box clips vertically too. Every
    // piece of a control that carries something to read (a floated label, a value, an icon) has to
    // stay inside it: the strip reserves 3px on each side for exactly that.
    const clipped = await page.evaluate(() => {
      const strip = document.querySelector('[data-testid="page-toolbar-filters"], [data-testid="list-page-filters"]') as HTMLElement | null
      if (!strip) return { count: 0, bad: ['no filter strip on this page'] }
      const sRect = strip.getBoundingClientRect()
      // Controls, and the leaves that carry text (a floated label, a value): both must sit inside.
      const parts = new Set<HTMLElement>(strip.querySelectorAll<HTMLElement>('input, button, textarea, label, [role="img"]'))
      for (const el of Array.from(strip.querySelectorAll<HTMLElement>('*'))) {
        if (el.children.length === 0 && (el.textContent ?? '').trim() !== '') parts.add(el)
      }
      const bad: string[] = []
      for (const part of parts) {
        const r = part.getBoundingClientRect()
        if (r.height === 0 || r.width === 0) continue
        if (r.top < sRect.top - 0.5 || r.bottom > sRect.bottom + 0.5) {
          bad.push(`${part.textContent?.trim()}: ${r.top}..${r.bottom} outside the strip ${sRect.top}..${sRect.bottom}`)
        }
      }
      return { count: parts.size, bad }
    })
    expect(clipped.count).toBeGreaterThan(0)
    expect(clipped.bad).toEqual([])
  })
})
