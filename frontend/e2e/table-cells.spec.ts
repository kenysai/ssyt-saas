import { expect, test, type Page } from '@playwright/test'

// A cell keeps its content inside itself.
//
// A long name, a list of departments or a chip that has grown wider than its column used to be drawn over the
// neighbouring cell — the text of one column ran into the next. Plain-text columns ellipsise (antd's `ellipsis`),
// but a column with a custom cell does not, on purpose (a button must not be clipped mid-control), so the cell
// itself clips. This walks the widest tables the app has and asks the layout: is any cell's content wider than the
// cell, and is the clip in place to hold it back.
const TABLES = ['/employees', '/projects', '/hr/candidates', '/assets/list', '/system-settings']

const LOADED = { timeout: 30_000 }

/** How many cells hold content wider than themselves, and how many of those clip it. */
async function cells(page: Page) {
  await expect(page.getByRole('progressbar')).toHaveCount(0, LOADED)
  return page.evaluate(() => {
    const body = [...document.querySelectorAll('.ant-table-tbody > tr > td')] as HTMLElement[]
    let wide = 0
    const unclipped: string[] = []
    for (const cell of body) {
      // scrollWidth is the content's width, clientWidth what the cell shows; a cell whose content is wider is the
      // case this guards, and it must be clipping (the cell's own overflow, or the text's own ellipsis).
      if (cell.scrollWidth <= cell.clientWidth + 1) continue
      wide += 1
      const style = getComputedStyle(cell)
      const clips = style.overflowX !== 'visible' || style.textOverflow === 'ellipsis'
      if (!clips) unclipped.push(`${cell.dataset.field ?? '?'}: "${cell.textContent?.trim().slice(0, 40)}"`)
    }
    return { cells: body.length, wide, unclipped }
  })
}

test.describe('table cells', () => {
  test.setTimeout(120_000)
  for (const route of TABLES) {
    test(`${route}: a cell wider than its column clips its content instead of drawing over the next`, async ({ page }) => {
      await page.goto(route)
      // The clip is what holds a wide cell back, so it is asserted on every route — whether the rows happen to
      // hold a value wide enough to need it is up to the data (the check below covers that case when it is there).
      const clips = await page.locator('.ant-table-tbody > tr > td').first().evaluate((cell) => {
        const style = getComputedStyle(cell)
        return style.overflowX !== 'visible' || style.textOverflow === 'ellipsis'
      })
      expect(clips, `${route}: the cells do not clip their content`).toBe(true)
      const seen = await cells(page)
      // the page must have a table with rows, or this proves nothing
      expect(seen.cells, `${route} has no rows to check`).toBeGreaterThan(3)
      expect(seen.unclipped, `${route}: ${seen.wide} cells hold more than the cell shows`).toEqual([])
    })
  }
})
