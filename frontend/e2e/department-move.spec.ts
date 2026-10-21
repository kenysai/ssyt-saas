import { expect, test, type Locator, type Page } from '@playwright/test'
import { Api, t, toast, uniq } from './helpers'

interface Node {
  id: number
  parent_id?: number | null
  children?: Node[]
}

// Dragging a department by its handle onto another row: the top quarter of the row puts it in front, the bottom
// quarter behind, the middle inside. Moving to another parent asks first; reordering among siblings does not.
test.describe('department tree: drag and drop across levels', () => {
  let api: Api
  const created: number[] = []
  test.beforeAll(async () => {
    api = await Api.create()
  })
  test.afterAll(async () => {
    for (const id of [...created].reverse()) await api.del(`/api/departments/${id}`) // children before parents
    await api.dispose()
  })

  async function make(name: string, parent?: number) {
    const d = await api.createDepartment(name, parent)
    created.push(d.id)
    return d
  }

  async function find(id: number): Promise<{ node: Node; parent: number | null; siblings: number[] } | null> {
    const tree = await api.get<{ departments: Node[] }>('/api/departments/tree')
    const walk = (list: Node[], parent: number | null): ReturnType<typeof find> extends Promise<infer R> ? R : never => {
      for (const n of list) {
        if (n.id === id) return { node: n, parent, siblings: list.map((x) => x.id) }
        const hit = walk(n.children ?? [], n.id)
        if (hit) return hit
      }
      return null
    }
    return walk(tree.departments, null)
  }

  async function openEditor(page: Page) {
    await page.goto('/departments')
    await page.getByRole('tab', { name: t('org.tab.edit') }).click()
  }

  const row = (page: Page, id: number) => page.getByTestId(`dept-row-${id}`)
  const handle = (page: Page, id: number, name: string) => row(page, id).getByRole('button', { name: t('deptSettings.action.drag', { name }) })

  async function drag(page: Page, from: Locator, onto: Locator, where: 'top' | 'middle' | 'bottom') {
    const h = (await from.boundingBox())!
    const r = (await onto.boundingBox())!
    await page.mouse.move(h.x + h.width / 2, h.y + h.height / 2)
    await page.mouse.down()
    await page.mouse.move(h.x + h.width / 2 + 20, h.y + h.height / 2 + 20, { steps: 4 }) // past the distance that starts a drag
    await page.mouse.move(r.x + r.width / 2, r.y + r.height * { top: 0.1, middle: 0.5, bottom: 0.9 }[where], { steps: 15 })
    await page.mouse.up()
  }

  const confirmDialog = (page: Page) => page.getByRole('dialog').filter({ hasText: t('deptSettings.move.title') })

  // Answers the confirmation. For a few milliseconds after a drop the drag library swallows the next click (so that
  // releasing the mouse does not also click what is under it): a person cannot click that fast, a test can, so click
  // until the dialog is gone.
  async function answer(page: Page, button: string) {
    const dialog = confirmDialog(page)
    await expect(dialog).toBeVisible()
    await expect(async () => {
      await dialog.getByRole('button', { name: button }).click({ timeout: 1000 })
      await expect(dialog).toHaveCount(0, { timeout: 1000 })
    }).toPass()
  }

  test('a sub-department can be dropped inside a department of another branch, after a confirmation', async ({ page }) => {
    const a = await make(uniq('MoveA'))
    const b = await make(uniq('MoveB'))
    const a1 = await make(uniq('MoveA1'), a.id)
    await openEditor(page)
    await expect(row(page, a1.id)).toBeVisible()

    await drag(page, handle(page, a1.id, a1.name), row(page, b.id), 'middle')
    const dialog = confirmDialog(page)
    await expect(dialog).toContainText(a1.name)
    await expect(dialog).toContainText(b.name)
    expect((await find(a1.id))!.parent).toBe(a.id) // nothing happens before the answer
    await answer(page, t('common.action.confirm'))

    await expect.poll(async () => (await find(a1.id))!.parent).toBe(b.id)
  })

  test('declining the confirmation leaves the tree as it was', async ({ page }) => {
    const a = await make(uniq('KeepA'))
    const b = await make(uniq('KeepB'))
    const a1 = await make(uniq('KeepA1'), a.id)
    await openEditor(page)
    await expect(row(page, a1.id)).toBeVisible()

    await drag(page, handle(page, a1.id, a1.name), row(page, b.id), 'middle')
    await answer(page, t('common.action.cancel'))
    expect((await find(a1.id))!.parent).toBe(a.id)
  })

  test('a sub-department can be taken up to the top level, next to the department it was dropped beside', async ({ page }) => {
    const a = await make(uniq('TopA'))
    const a1 = await make(uniq('TopA1'), a.id)
    await openEditor(page)
    await expect(row(page, a1.id)).toBeVisible()

    await drag(page, handle(page, a1.id, a1.name), row(page, a.id), 'bottom') // behind A, at A's level
    await answer(page, t('common.action.confirm'))

    await expect.poll(async () => (await find(a1.id))!.parent).toBeNull()
    const placed = (await find(a1.id))!.siblings
    expect(placed.indexOf(a1.id)).toBe(placed.indexOf(a.id) + 1)
  })

  test('reordering among siblings needs no confirmation', async ({ page }) => {
    const p = await make(uniq('Order'))
    const k = [await make(`${p.name}-1`, p.id), await make(`${p.name}-2`, p.id), await make(`${p.name}-3`, p.id)]
    await openEditor(page)
    await expect(row(page, k[2].id)).toBeVisible()

    await drag(page, handle(page, k[2].id, k[2].name), row(page, k[0].id), 'top') // the last one to the front
    await expect(confirmDialog(page)).toHaveCount(0)
    await expect.poll(async () => (await find(k[0].id))!.siblings).toEqual([k[2].id, k[0].id, k[1].id])
  })

  test('a move the server refuses is told by its reason, and the tree stays as it was', async ({ page }) => {
    const a = await make(uniq('CycleA'))
    const b = await make(uniq('CycleB'))
    const a1 = await make(uniq('CycleA1'), a.id)
    await openEditor(page)
    await expect(row(page, a1.id)).toBeVisible()

    await drag(page, handle(page, a1.id, a1.name), row(page, b.id), 'middle')
    await expect(confirmDialog(page)).toBeVisible()
    // meanwhile someone else puts B under A1: moving A1 under B would now make a loop
    await api.put(`/api/departments/${b.id}/move`, { parent_id: a1.id })
    const answered = page.waitForResponse((r) => r.url().endsWith(`/api/departments/${a1.id}/move`) && r.request().method() === 'PUT')
    await answer(page, t('common.action.confirm'))

    const res = await answered
    expect(res.status()).toBe(400)
    expect((await res.json()).error.code).toBe('DEPARTMENT_CYCLE')
    await expect(toast(page, t('errors.DEPARTMENT_CYCLE'))).toBeVisible()
    await expect(toast(page, t('deptSettings.toast.moveFailed'))).toHaveCount(0)
    expect((await find(a1.id))!.parent).toBe(a.id)
    await api.put(`/api/departments/${b.id}/move`, { parent_id: null }) // so that the clean-up can delete them
  })

  test('a department cannot be dropped into its own sub-department', async ({ page }) => {
    const a = await make(uniq('SelfA'))
    const a1 = await make(uniq('SelfA1'), a.id)
    await openEditor(page)
    await expect(row(page, a1.id)).toBeVisible()

    await drag(page, handle(page, a.id, a.name), row(page, a1.id), 'middle')
    await expect(confirmDialog(page)).toHaveCount(0)
    expect((await find(a.id))!.parent).toBeNull()
    expect((await find(a1.id))!.parent).toBe(a.id)
  })
})
