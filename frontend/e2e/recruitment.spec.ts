import { expect, test } from '@playwright/test'
import { Api, cascaderInput, muiSelect, cascaderRow, gridRow, t, uniq } from './helpers'

test.describe('recruitment jobs', () => {
  let api: Api
  const deptIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of deptIds.reverse()) await api.del(`/api/departments/${id}`)
    await api.dispose()
  })

  test('new job dialog picks the department with the single cascader', async ({ page }) => {
    const parent = await api.createDepartment(uniq('JDeptP'))
    const child = await api.createDepartment(uniq('JDeptC'), parent.id)
    deptIds.push(parent.id, child.id)
    const title = uniq('Job')

    await page.goto('/hr/jobs')
    await page.getByRole('button', { name: t('hr.job.action.create') }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('hr.job.field.title')).fill(title)
    const dept = cascaderInput(dialog, t('hr.job.field.department'))
    await dept.click()
    await cascaderRow(page, parent.name).click()
    await cascaderRow(page, child.name).click() // leaf closes the popover
    await expect(page.getByRole('presentation').getByRole('button', { name: child.name })).toHaveCount(0)
    await expect(dept).toHaveValue(`${parent.name} / ${child.name}`)

    await muiSelect(dialog, t('hr.job.field.employmentType')).click()
    await page.getByRole('option', { name: t('hr.job.employmentType.full_time') }).click()
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(page.getByRole('alert').filter({ hasText: t('hr.job.toast.createSuccess') })).toBeVisible()

    await page.getByPlaceholder(t('hr.job.filter.searchTitle')).fill(title)
    await expect(gridRow(page, title)).toBeVisible()

    const jobs = await api.get<{ items: { id: number; title: string }[] }>(`/api/jobs?title=${encodeURIComponent(title)}`)
    for (const j of jobs.items) await api.del(`/api/jobs/${j.id}`)
  })
})
