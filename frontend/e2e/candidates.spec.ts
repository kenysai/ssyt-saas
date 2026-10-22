import { expect, test } from '@playwright/test'
import { Api, gridRow, muiSelect, t, toast, uniq } from './helpers'

test.describe('recruitment candidates', () => {
  let api: Api
  const candidateIds: number[] = []
  const jobIds: number[] = []
  const teamIds: number[] = []
  test.beforeAll(async () => { api = await Api.create() })
  test.afterAll(async () => {
    for (const id of candidateIds) await api.purgeCandidate(id)
    for (const id of jobIds) await api.del(`/api/jobs/${id}`)
    for (const id of teamIds) await api.del(`/api/project-teams/${id}`)
    await api.dispose()
  })

  test('enter a candidate by hand, find them by name and by a filter, and open the record', async ({ page }) => {
    const team = await api.createTeam(uniq('Team'))
    teamIds.push(team.id)
    const job = await api.createJob(uniq('Job'), team.id)
    jobIds.push(job.id)
    const name = uniq('Cand')
    const other = await api.createCandidate(uniq('Other'))
    candidateIds.push(other.id)

    await page.goto('/hr/candidates')
    await page.getByRole('button', { name: t('recruit.action.createCandidate') }).click()
    // "录入候选人" opens the resume upload; the manual form is the link inside it
    await page.getByRole('dialog').getByRole('button', { name: t('recruit.intake.upload.manualLink') }).click()
    const dialog = page.getByRole('dialog')
    // required fields are checked before anything is sent
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(toast(page, t('recruit.message.nameRequired'))).toBeVisible()
    await dialog.getByLabel(t('recruit.field.name')).fill(name)
    await dialog.getByLabel(t('recruit.field.phone')).fill(`13${String(Date.now()).slice(-9)}`)
    await dialog.getByRole('combobox', { name: t('recruit.field.job_id') }).click()
    await page.getByRole('option', { name: `${team.name} - ${job.title}` }).click()
    await dialog.getByLabel(t('recruit.field.resume_text')).fill('five years of Go')
    await dialog.getByRole('button', { name: t('common.action.create') }).click()
    await expect(toast(page, t('recruit.toast.createSuccess'))).toBeVisible()

    // the new record opens at once
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name }) })
    await expect(drawer).toBeVisible()
    await expect(drawer.getByText(job.title).first()).toBeVisible()
    await drawer.getByRole('button', { name: t('common.action.close') }).click()
    const created = (await api.get<{ items: { id: number; name: string; current_status: string }[] }>(`/api/candidates?keyword=${name}`)).items[0]
    candidateIds.push(created.id)
    expect(created.current_status).toBe('待审')

    // search: only the one with the name
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await expect(gridRow(page, name)).toBeVisible()
    await expect(gridRow(page, other.name)).toHaveCount(0)

    // the status filter: nobody of that name is at a later stage
    await muiSelect(page, t('recruit.filter.status')).click()
    await page.getByRole('option', { name: t('recruit.status.interview') }).click()
    await expect(gridRow(page, name)).toHaveCount(0)
    await muiSelect(page, t('recruit.filter.status')).click()
    await page.getByRole('option', { name: t('recruit.filter.allStatuses') }).click()
    await expect(gridRow(page, name)).toBeVisible()
  })

  test('rejecting needs a reason (and a note for "other"), leaves a timeline entry, and a note can be added and deleted', async ({ page }) => {
    const cand = await api.createCandidate(uniq('Cand'))
    candidateIds.push(cand.id)

    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(cand.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await page.getByRole('button', { name: cand.name, exact: true }).click()
    const drawer = page.getByRole('dialog', { name: t('recruit.drawer.title', { name: cand.name }) })

    // an ordinary move needs no question
    await drawer.getByRole('button', { name: t('recruit.status.shortlisted') }).click()
    await expect(toast(page, t('recruit.toast.statusSuccess', { status: t('recruit.status.shortlisted') }))).toBeVisible()

    // rejecting: no reason, no way to confirm; "other" also needs a note
    await drawer.getByRole('button', { name: t('recruit.status.rejected') }).click()
    const reject = page.getByRole('dialog', { name: t('recruit.dialog.reject') })
    const confirm = reject.getByRole('button', { name: t('recruit.action.confirmReject') })
    await expect(confirm).toBeDisabled()
    await reject.getByRole('button', { name: t('recruit.label.reasonOther') }).click()
    await expect(confirm).toBeDisabled()
    await expect(reject.getByText(t('recruit.warning.rejectNoteRequired'))).toBeVisible()
    await reject.getByRole('button', { name: t('recruit.label.reasonSalaryGap') }).click()
    await expect(confirm).toBeEnabled()
    await reject.getByLabel(t('recruit.field.rejectNote')).fill('wants twice the budget')
    await confirm.click()
    await expect(toast(page, t('recruit.toast.statusSuccess', { status: t('recruit.status.rejected') }))).toBeVisible()

    const after = await api.get<{ current_status: string; rejection_reason: string; rejection_note: string }>(`/api/candidates/${cand.id}`)
    expect(after).toMatchObject({ current_status: '淘汰', rejection_reason: '薪资差距', rejection_note: 'wants twice the budget' })
    await expect(drawer.getByText(t('recruit.label.rejectionReason', { reason: t('recruit.label.reasonSalaryGap') }), { exact: false }).first()).toBeVisible()
    // the timeline says so: from "to schedule" to "rejected", with the reason
    const events = drawer.getByTestId('timeline-event')
    await expect(events.filter({ hasText: '薪资差距' }).first()).toBeVisible()

    // leaving "rejected" asks first
    await drawer.getByRole('button', { name: t('recruit.status.review') }).click()
    await expect(page.getByRole('dialog', { name: t('recruit.dialog.confirmMove.fromRejected.title', { status: t('recruit.status.review') }) })).toBeVisible()
    await page.getByRole('button', { name: t('common.action.cancel') }).click()

    // a note: added, shown, deleted
    const text = `call notes ${cand.name}`
    await drawer.getByLabel(t('recruit.field.note')).fill(text)
    await drawer.getByRole('button', { name: t('recruit.action.saveNote') }).click()
    const noteEvent = events.filter({ hasText: text })
    await expect(noteEvent).toBeVisible()
    await noteEvent.getByRole('button', { name: t('common.action.delete') }).click()
    await page.getByRole('dialog', { name: t('recruit.dialog.deleteNote') }).getByRole('button', { name: t('common.action.delete') }).click()
    await expect(noteEvent).toHaveCount(0)
  })

  test('delete moves a candidate to the recycle bin, and restoring brings them back', async ({ page }) => {
    const cand = await api.createCandidate(uniq('Cand'))
    candidateIds.push(cand.id)

    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(cand.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await expect(gridRow(page, cand.name)).toBeVisible()
    await page.getByRole('button', { name: `${t('common.action.delete')} ${cand.name}` }).click()
    await page.getByRole('dialog').getByRole('button', { name: t('common.action.delete') }).click()
    await expect(toast(page, t('recruit.toast.deleteSuccess'))).toBeVisible()
    await expect(gridRow(page, cand.name)).toHaveCount(0)

    await page.goto('/hr/trash')
    await page.getByPlaceholder(t('recruit.filter.searchTrash')).fill(cand.name)
    await expect(gridRow(page, cand.name)).toBeVisible()
    await page.getByRole('button', { name: `${t('recruit.action.restore')} ${cand.name}` }).click()
    await page.getByRole('dialog').getByRole('button', { name: t('recruit.action.restore'), exact: true }).click()
    await expect(toast(page, t('recruit.toast.restoreSuccess'))).toBeVisible()
    await expect(gridRow(page, cand.name)).toHaveCount(0)

    await page.goto('/hr/candidates')
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).fill(cand.name)
    await page.getByPlaceholder(t('recruit.filter.searchKeyword')).press('Enter')
    await expect(gridRow(page, cand.name)).toBeVisible()
  })

  test('a deleted candidate whose number a new record took cannot be restored: the conflict is told, and batch restore reports it', async ({ page }) => {
    const old = await api.createCandidate(uniq('Old'))
    candidateIds.push(old.id)
    await api.raw().delete(`/api/candidates/${old.id}`)
    const fresh = await api.createCandidate(uniq('Fresh'), { phone: old.phone })
    candidateIds.push(fresh.id)
    const plain = await api.createCandidate(uniq('Plain'))
    candidateIds.push(plain.id)
    await api.raw().delete(`/api/candidates/${plain.id}`)

    await page.goto('/hr/trash')
    await page.getByRole('checkbox', { name: t('recruit.filter.dupOnly') }).check()
    await expect(gridRow(page, old.name)).toContainText(t('recruit.label.activeDuplicate'))
    await expect(gridRow(page, plain.name)).toHaveCount(0)

    await page.getByRole('button', { name: `${t('recruit.action.restore')} ${old.name}` }).click()
    await page.getByRole('dialog').getByRole('button', { name: t('recruit.action.restore'), exact: true }).click()
    const conflict = page.getByRole('dialog', { name: t('recruit.dialog.restoreConflict') })
    await expect(conflict).toContainText(fresh.name)
    await expect(conflict).toContainText(old.phone)
    await conflict.getByRole('button', { name: t('recruit.action.gotIt') }).click()

    // batch: both selected, the plain one comes back, the old one is reported
    await page.getByRole('checkbox', { name: t('recruit.filter.dupOnly') }).uncheck()
    await page.getByPlaceholder(t('recruit.filter.searchTrash')).fill('E2E')
    await expect(gridRow(page, old.name)).toBeVisible()
    for (const n of [old.name, plain.name]) {
      // a click and then the state, not check(): the grid re-renders the row right after the click
      await gridRow(page, n).getByRole('checkbox').click()
      await expect(gridRow(page, n).getByRole('checkbox')).toBeChecked()
    }
    await page.getByRole('button', { name: t('recruit.action.restoreBatch') }).click()
    await page.getByRole('dialog').getByRole('button', { name: t('recruit.action.restoreBatch') }).click()
    await expect(page.getByRole('dialog', { name: t('recruit.dialog.restoreConflict') })).toContainText(old.name)
    const live = await api.get<{ items: { id: number }[] }>(`/api/candidates?keyword=${plain.name}`)
    expect(live.items.map((c) => c.id)).toEqual([plain.id])
    const stillTrashed = await api.get<{ items: { id: number }[] }>(`/api/candidates/trash?keyword=${old.name}`)
    expect(stillTrashed.items.map((c) => c.id)).toEqual([old.id])
  })
})
