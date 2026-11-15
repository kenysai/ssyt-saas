import { expect, test } from '@playwright/test'
import { Api, gridRow, selectControl, pickOption, t, toast, uniq } from './helpers'

test.describe('recruitment project teams and jobs', () => {
  let api: Api
  const teamIds: number[] = []
  const jobIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of jobIds) await api.del(`/api/jobs/${id}`)
    for (const id of teamIds) await api.del(`/api/project-teams/${id}`)
    await api.dispose()
  })

  test('create a team with a question template, then a job under it, and filter the jobs by the team', async ({ page }) => {
    const teamName = uniq('Team')
    const jobTitle = uniq('Job')
    const question = `Question ${teamName}`

    await page.goto('/hr/teams')
    await page.getByRole('button', { name: t('recruit.action.createTeam') }).click()
    let dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('recruit.field.teamName')).fill(teamName)
    await dialog.getByLabel(t('recruit.field.description')).fill('what the team does')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('recruit.toast.teamCreated'))).toBeVisible()
    await expect(gridRow(page, teamName)).toBeVisible()
    const team = (await api.get<{ id: number; name: string }[]>('/api/project-teams')).find((x) => x.name === teamName)!
    teamIds.push(team.id)

    // the question template
    await page.getByRole('button', { name: `${t('recruit.dialog.stabilityTemplate')} ${teamName}` }).click()
    dialog = page.getByRole('dialog')
    await dialog.getByPlaceholder(t('recruit.placeholder.newQuestion')).fill(question)
    await dialog.getByPlaceholder(t('recruit.placeholder.newQuestion')).press('Enter')
    await expect(dialog.getByLabel(t('recruit.label.questionN', { n: 1 }))).toHaveValue(question)
    await dialog.getByRole('button', { name: t('recruit.action.saveTemplate') }).click()
    await expect(toast(page, t('recruit.toast.templateSaved'))).toBeVisible()
    await expect(gridRow(page, teamName)).toContainText(t('recruit.label.questionCount', { count: 1 }))
    await expect.poll(async () => (await api.get<{ id: number; stability_template: string[] }[]>('/api/project-teams')).find((x) => x.id === team.id)?.stability_template).toEqual([question])

    // a job under the team: the rims fields, and the rule that the salary floor cannot exceed the ceiling
    await page.goto('/hr/jobs')
    await page.getByRole('button', { name: t('recruit.action.createJob') }).click()
    dialog = page.getByRole('dialog')
    await dialog.getByLabel(t('recruit.field.title')).fill(jobTitle)
    await dialog.getByRole('combobox', { name: t('recruit.field.project_team_id') }).click()
    await pickOption(page, teamName)
    await dialog.getByLabel(t('recruit.field.base_location')).fill('无锡')
    await dialog.getByLabel(t('recruit.field.salary_min')).fill('30')
    await dialog.getByLabel(t('recruit.field.salary_max')).fill('20')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    // the rule is said under the ceiling's box, and nothing was created
    await expect(dialog.getByText(t('recruit.message.salaryRange'))).toBeVisible()
    await dialog.getByLabel(t('recruit.field.salary_min')).fill('15')
    await dialog.getByLabel(t('recruit.field.salary_max')).fill('25')
    await dialog.getByRole('button', { name: t('common.action.save') }).click()
    await expect(toast(page, t('recruit.toast.jobCreated'))).toBeVisible()

    const jobs = await api.get<{ id: number; title: string; salary_min: number; salary_max: number; headcount: number; status: string }[]>('/api/jobs')
    const job = jobs.find((j) => j.title === jobTitle)!
    jobIds.push(job.id)
    expect(job).toMatchObject({ salary_min: 15, salary_max: 25, headcount: 1, status: '招聘中' })

    // filter by the team
    await selectControl(page, t('recruit.filter.team')).click()
    await pickOption(page, teamName)
    await expect(gridRow(page, jobTitle)).toBeVisible()
    await expect(gridRow(page, jobTitle)).toContainText('15-25K')
  })

  test('a job that candidates refer to cannot be deleted, and the reason is told', async ({ page }) => {
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id)
    jobIds.push(job.id)
    const cand = await api.createCandidate(uniq('Cand'), { job_id: job.id })

    try {
      await page.goto('/hr/jobs')
      await page.getByRole('button', { name: `${t('common.action.delete')} ${job.title}` }).click()
      await page.getByRole('dialog').getByRole('button', { name: t('common.action.delete') }).click()
      await expect(toast(page, t('recruit.message.jobInUse'))).toBeVisible()
      await expect(gridRow(page, job.title)).toBeVisible()
    } finally {
      await api.purgeCandidate(cand.id)
    }
  })
})
