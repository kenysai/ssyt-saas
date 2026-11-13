import { expect, test } from '@playwright/test'
import { Api, gridRow, t, uniq } from './helpers'

// The home page: what needs action first, the headline figures that open their lists, and only the blocks of the
// modules the person has a menu for.
test.describe('dashboard', () => {
  let api: Api
  const employeeIds: number[] = []
  const projectIds: number[] = []
  const clientIds: number[] = []
  const roleIds: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
  })
  test.afterAll(async () => {
    for (const id of projectIds) await api.del(`/api/projects/${id}`)
    for (const id of employeeIds) await api.del(`/api/employees/${id}`)
    for (const id of clientIds) await api.del(`/api/clients/${id}`)
    for (const id of roleIds) await api.del(`/api/roles/${id}`)
    await api.dispose()
  })

  test('lists the allocation issues to act on, each opening just the people it counts', async ({ page }) => {
    // one active employee on no project (idle) and one fully assigned (not an issue)
    const idle = await api.createEmployee(uniq('IdleEmp'), { hire_date: '2024-02-01' })
    const full = await api.createEmployee(uniq('FullEmp'), { hire_date: '2024-02-01' })
    employeeIds.push(idle.id, full.id)
    const client = await api.createClient(uniq('DashClient'))
    clientIds.push(client.id)
    const project = await api.createActiveProject(uniq('DashProj'), client.id)
    projectIds.push(project.id)
    await api.post('/api/allocations/assignments', { employee_id: full.id, project_id: project.id, join_date: '2024-02-01', allocation_pct: 100 })

    await page.goto('/')
    await expect(page.getByRole('heading', { name: new RegExp(t('report.dashboard.greeting', { name: '.*' })) })).toBeVisible()
    const attention = page.getByText(t('report.dashboard.attention.title')).locator('xpath=ancestor::*[@data-testid="dashboard-attention"][1]')
    const row = attention.getByRole('button', { name: new RegExp(t('report.dashboard.attention.allocationIdle').slice(0, 5)) })
    await expect(row).toBeVisible()
    const counted = Number((await row.innerText()).match(/\d+/)?.[0])
    expect(counted).toBeGreaterThan(0)
    await row.click()

    // the page opens on the idle people: the one without a project is listed, the fully assigned one is not
    await expect(page).toHaveURL(/\/allocation\?state=idle$/)
    await expect(gridRow(page, idle.name)).toBeVisible()
    await expect(gridRow(page, full.name)).toHaveCount(0)
    // the page it lands on opens on the gap list, with the idle chip holding the count the card showed
    await expect(page.getByRole('tab', { name: t('allocation.tab.scheduling') })).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByText(new RegExp(`^${t('allocation.stat.idle')} \\d+$`))).toBeVisible()
    // and it lists exactly the people the button counted: the count and the rows read one day status, on the server
    // the total the list reports, which antd states as "共 N 条"
    const listed = Number((await page.locator('.ant-pagination-total-text').innerText()).match(/\d+(?=\D*$)/)?.[0])
    expect(listed).toBe(counted)

    // clearing the chip keeps the gap list; the person at exactly 100% is on the full list, a tab away
    await page.getByText(new RegExp(`^${t('allocation.stat.idle')} \\d+$`)).click()
    await expect(gridRow(page, idle.name)).toBeVisible()
    await expect(gridRow(page, full.name)).toHaveCount(0)
    await page.getByRole('tab', { name: t('allocation.tab.all') }).click()
    await expect(gridRow(page, full.name)).toBeVisible()
  })

  test('counts the project ending soon in the box, and draws the structures of the staff', async ({ page }) => {
    const client = await api.createClient(uniq('EndClient'))
    clientIds.push(client.id)
    const project = await api.createActiveProject(uniq('EndingProj'), client.id)
    projectIds.push(project.id)
    const end = new Date(Date.now() + 5 * 86400000).toISOString().slice(0, 10)
    await api.put(`/api/projects/${project.id}`, { estimated_end_date: end })

    await page.goto('/')
    // the box counts the projects ending soon instead of listing them: the pill carries the number, and the page
    // behind it is where a reader goes for the names
    const box = page.getByTestId('dashboard-attention')
    const soon = box.getByRole('button', { name: t('report.dashboard.attention.projectsEnding') })
    await expect(soon).toBeVisible()
    await expect(soon).toContainText(t('report.dashboard.attention.chip.ending'))
    await expect(box.getByText(project.name)).toHaveCount(0)
    await expect(box.getByText(end)).toHaveCount(0)
    await soon.click()
    await expect(page).toHaveURL(/\/projects$/)

    // the structures are charts; the ones that were not worth watching are gone
    await page.goto('/')
    for (const key of ['unitStructure', 'clientShare', 'positionStructure', 'levelStructure']) {
      await expect(page.getByText(t(`report.chart.${key}`))).toBeVisible()
    }
    await expect(page.getByText('招聘管道')).toHaveCount(0)

    // the two rings of the row are the same size: each is as tall as its card has room for, and the list beside it
    // takes a column of a fixed width, so neither ring is sized by the names of the other
    const rings = await page.evaluate(() =>
      [...document.querySelectorAll('[data-testid="donut-ring"]')].map((ring) => {
        const row = ring.parentElement as HTMLElement
        const box = ring.getBoundingClientRect()
        return {
          fill: Math.round((box.height / row.getBoundingClientRect().height) * 100) / 100,
          size: Math.round(box.width),
        }
      }),
    )
    expect(rings).toHaveLength(2)
    // a ring of a fixed size in a taller card leaves bands of empty card above and below it
    for (const { fill } of rings) expect(fill).toBeGreaterThan(0.75)
    expect(Math.abs(rings[0].size - rings[1].size)).toBeLessThanOrEqual(2)
  })

  test('the charts come along with the window as it is dragged, and are drawn sharp once it stops', async ({ page }) => {
    await page.goto('/')
    await expect(page.getByText(t('report.chart.unitStructure'))).toBeVisible()

    // read on every frame of the drag: what the chart was drawn at (raster), what the box it sits in now is, and the
    // drawing's own width. A drag is a run of small moves, and between two of them the drawing is stretched to the
    // box — that is what is seen as the chart coming along with the window rather than waiting for it to stop.
    await page.evaluate(() => {
      type Sample = { content: number; rendered: number; raster: number; out: number; squash: number }
      const page = window as unknown as { __log: Sample[]; __sampling: number }
      const cards = [...document.querySelectorAll('[data-testid="structure-grid"] > *')] as HTMLElement[]
      page.__log = []
      const tick = () => {
        const canvas = cards[0]?.querySelector('canvas')
        const ring = cards[1]?.querySelector('[data-testid="donut-ring"] canvas')
        const drawnIn = cards[0] ? Math.round(cards[0].getBoundingClientRect().width) - 32 : 0 // the card's own padding
        if (canvas) {
          const rendered = Math.round(canvas.getBoundingClientRect().width)
          const ringBox = ring?.getBoundingClientRect()
          page.__log.push({
            content: drawnIn,
            rendered,
            raster: canvas.width,
            out: rendered - drawnIn,
            squash: ringBox ? Math.round(Math.abs(ringBox.width - ringBox.height)) : 0,
          })
        }
        page.__sampling = requestAnimationFrame(tick)
      }
      page.__sampling = requestAnimationFrame(tick)
    })
    const frames = () =>
      page.evaluate(
        () =>
          (window as unknown as { __log: { content: number; rendered: number; raster: number; out: number; squash: number }[] })
            .__log,
      )
    const stop = async () => {
      const log = await frames()
      await page.evaluate(() => cancelAnimationFrame((window as unknown as { __sampling: number }).__sampling))
      return log
    }

    for (const width of [1400, 1360, 1320, 1280, 1240, 1200]) {
      await page.setViewportSize({ width, height: 900 })
      await page.waitForTimeout(45)
    }
    const dragged = await stop()
    expect(dragged.length).toBeGreaterThan(3)
    // it came along with the window: at no frame did the drawing hang out of the card it is in, which it used to do
    // for the whole drag and then stop doing all at once
    expect(Math.max(...dragged.map((f) => f.out))).toBeLessThanOrEqual(2)
    expect(new Set(dragged.map((f) => f.rendered)).size).toBeGreaterThanOrEqual(3)
    // the ring is drawn into a square box and is stretched to it, so the circle stays a circle rather than an ellipse
    expect(Math.max(...dragged.map((f) => f.squash))).toBeLessThanOrEqual(1)

    // the four cards are one size: a chart's drawn width must not be what holds a card open
    const cards = await page.evaluate(() =>
      [...document.querySelectorAll('[data-testid="structure-grid"] > *')].map((card) =>
        Math.round(card.getBoundingClientRect().width),
      ),
    )
    expect(cards).toHaveLength(4)
    expect(Math.max(...cards) - Math.min(...cards)).toBeLessThanOrEqual(1)

    // and once the window has stopped, every chart is drawn again at the size of the box it is in: the stretched
    // drawing is replaced by a sharp one rather than left blurred
    await expect
      .poll(async () => (await frames()).at(-1)?.raster)
      .toBeGreaterThan(0)
    await expect
      .poll(async () =>
        page.evaluate(() => {
          const canvases = [...document.querySelectorAll('[data-testid="structure-grid"] > *')].map((card) =>
            card.querySelector('canvas'),
          )
          if (canvases.length !== 4 || canvases.some((canvas) => !canvas)) return 99
          return Math.max(
            ...canvases.map((canvas) =>
              Math.abs(Math.round(canvas!.getBoundingClientRect().width) - canvas!.width),
            ),
          )
        }),
      )
      // the raster is the width of the box it is drawn in, to the pixel: a chart still waiting to be drawn keeps the
      // width it had, and one left stretched would be blurred for good
      .toBeLessThanOrEqual(2)
  })

  test('the headline figures open their lists', async ({ page }) => {
    await page.goto('/')
    await page.getByRole('button', { name: t('report.dashboard.allEmployees') }).click()
    await expect(page).toHaveURL(/\/employees$/)
  })

  test('the onboarding page opens on the risk the dashboard linked to', async ({ page }) => {
    await page.goto('/hr/onboarding?risk=overdue')
    // the risk filter shows "overdue" chosen, as if it had been picked by hand. antd's combobox input always has an
    // empty value and the chosen text sits in the .ant-select around it, so the text is read from there.
    const risk = page.getByRole('combobox', { name: t('recruit.filter.onboardingRisk') })
    await expect(page.locator('.ant-select').filter({ has: risk })).toContainText(t('recruit.label.onboarding.riskFilter_overdue'))
  })

  test('the report menu has no overview any more: the group opens its first report', async ({ page }) => {
    await page.goto('/reports')
    await expect(page).toHaveURL(/\/reports\/employee-allocation$/)
    await expect(page.getByRole('button', { name: t('nav.reportsEmployeeAllocation') })).toBeVisible()
  })

  test('a role with the dashboard menu and no data permission is told there is nothing to show', async ({ page }) => {
    // the blocks come from the menus of the other modules, so a role that has only the dashboard has none of them
    const roleName = uniq('DashNone')
    const role = await api.post<{ id: number }>('/api/roles', {
      code: roleName.toLowerCase(),
      name: roleName,
      menu_codes: ['menu:dashboard'],
      data_scope: 'all',
    })
    roleIds.push(role.id)
    // the figures are only served to someone who may read reports; without it the page fails instead of emptying
    await api.put(`/api/roles/${role.id}/permissions`, { permission_codes: ['report:view'] })

    await page.goto('/')
    // choosing a role reloads the page; wait for that, or the next step runs into it
    await page.getByRole('button', { name: t('nav.mockIdentity') }).click()
    const reloaded = page.waitForEvent('load')
    await page.getByRole('menuitem', { name: roleName }).click()
    await reloaded
    await expect(page.getByText(t('report.dashboard.nothingForYou'))).toBeVisible()
    await expect(page.getByRole('button', { name: t('report.dashboard.allEmployees') })).toHaveCount(0)
  })
})
