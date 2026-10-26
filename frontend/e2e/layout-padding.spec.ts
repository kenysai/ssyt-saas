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

async function offsets(page: Page) {
  await expect(page.getByRole('progressbar')).toHaveCount(0)
  return page.evaluate(() => {
    const panel = document.querySelector('main > div') as HTMLElement
    const first = panel.firstElementChild as HTMLElement
    const p = panel.getBoundingClientRect()
    const c = first.getBoundingClientRect()
    return { left: c.left - p.left, top: c.top - p.top, padding: getComputedStyle(panel).paddingLeft }
  })
}

test.describe('page padding', () => {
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
    await expect(page.getByRole('progressbar')).toHaveCount(0)

    const clipped = await page.evaluate(() => {
      const labels = Array.from(document.querySelectorAll<HTMLElement>('.MuiInputLabel-shrink'))
      const bad: string[] = []
      for (const label of labels) {
        const lRect = label.getBoundingClientRect()
        let parent = label.parentElement
        while (parent && parent !== document.body) {
          const style = getComputedStyle(parent)
          if (style.overflowX !== 'visible' || style.overflowY !== 'visible') {
            const pRect = parent.getBoundingClientRect()
            if (lRect.top < pRect.top - 0.5) {
              bad.push(`${label.textContent}: label top ${lRect.top} < container top ${pRect.top}`)
            }
          }
          parent = parent.parentElement
        }
      }
      return { count: labels.length, bad }
    })
    expect(clipped.count).toBeGreaterThan(0)
    expect(clipped.bad).toEqual([])
  })
})
