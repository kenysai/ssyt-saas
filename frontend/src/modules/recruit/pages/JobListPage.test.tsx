import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { jobApi, poolApi, teamApi, type Job, type ProjectTeam } from '../api'
import { JobListPage } from './JobListPage'

const job = { id: 3, title: 'Java 工程师', department: '研发', project_team_id: 1, project_team_name: '蚂蚁CMS', base_location: '无锡', headcount: 1, candidate_count: 2, onboarded_count: 0, salary_min: null, salary_max: null, status: '招聘中' } as unknown as Job

const apiError = (status: number, body: object) => Object.assign(new Error('Request failed'), { response: { status, data: { success: false, error: body } } })

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view', 'recruit:manage-jobs'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(jobApi, 'list').mockResolvedValue({ success: true, data: [job] })
  vi.spyOn(teamApi, 'list').mockResolvedValue({ success: true, data: [{ id: 1, name: '蚂蚁CMS' } as ProjectTeam] })
})
afterEach(() => vi.restoreAllMocks())

async function askToDelete() {
  renderWithProviders(<JobListPage />)
  await userEvent.click(await screen.findByRole('button', { name: '删除 Java 工程师' }))
  return screen.findByRole('dialog')
}

describe('JobListPage delete', () => {
  it('says that only candidates still in the pipeline block the delete, and that the others lose their job', async () => {
    const dialog = await askToDelete()
    expect(dialog.textContent).toContain('流程中的候选人')
    expect(dialog.textContent).toContain('回收站')
    expect(dialog.textContent).not.toContain('面试或笔试')
  })

  it('tells why a job with pipeline candidates is kept, in the words of the new rule', async () => {
    vi.spyOn(jobApi, 'remove').mockRejectedValue(apiError(409, { code: 'RECRUIT_JOB_IN_USE', message: 'server wording' }))
    const dialog = await askToDelete()
    await userEvent.click(within(dialog).getByRole('button', { name: '删除' }))
    const text = await screen.findByText(/仍有流程中的候选人/)
    expect(text.textContent).not.toContain('面试或笔试')
  })

  it('removes the job and says so when nothing blocks it', async () => {
    const remove = vi.spyOn(jobApi, 'remove').mockResolvedValue({ success: true, data: null })
    const dialog = await askToDelete()
    await userEvent.click(within(dialog).getByRole('button', { name: '删除' }))
    expect(remove).toHaveBeenCalledWith(3)
    expect(await screen.findByText('职位已删除')).toBeInTheDocument()
  })
})

describe('JobListPage find from the pool (M5)', () => {
  const asUser = (...permissions: string[]) => useAuthStore.setState({ permissions, user: { user_id: 'u', name: 'u', roles: [] } })
  const closed = { ...job, id: 4, title: '已关闭职位', status: '已结束' } as unknown as Job
  beforeEach(() => {
    vi.mocked(jobApi.list).mockResolvedValue({ success: true, data: [job, closed] })
    vi.spyOn(poolApi, 'list').mockResolvedValue({ success: true, data: { items: [], total: 0, page: 1, page_size: 500 } } as never)
  })

  it('offers the search on a vacancy that is hiring, to who may edit candidates, and opens the dialog for that vacancy', async () => {
    asUser('recruit:view', 'recruit:edit')
    renderWithProviders(<JobListPage />)
    const find = await screen.findByRole('button', { name: '从储备池找人 Java 工程师' })
    // checked before the dialog opens: an open dialog hides the page behind it from the queries
    expect(await screen.findByText('已关闭职位')).toBeInTheDocument() // its row is there, and has no such button
    expect(screen.queryByRole('button', { name: '从储备池找人 已关闭职位' })).not.toBeInTheDocument()
    await userEvent.click(find)
    expect(await screen.findByText('从储备池找人 · Java 工程师')).toBeInTheDocument()
  })

  it('offers nothing to who may not edit candidates, but the editing of the vacancy stays with who manages them', async () => {
    asUser('recruit:view', 'recruit:manage-jobs')
    renderWithProviders(<JobListPage />)
    expect(await screen.findByRole('button', { name: '编辑 Java 工程师' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /从储备池找人/ })).not.toBeInTheDocument()
  })
})
