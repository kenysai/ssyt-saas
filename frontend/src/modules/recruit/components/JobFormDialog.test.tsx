import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { jobApi, teamApi, type Job, type ProjectTeam } from '../api'
import { JobFormDialog } from './JobFormDialog'

const teams = [{ id: 1, name: '蚂蚁CMS' }, { id: 2, name: '巴西支付' }] as ProjectTeam[]

afterEach(() => vi.restoreAllMocks())

const show = (job?: Job) => {
  vi.spyOn(teamApi, 'list').mockResolvedValue({ success: true, data: teams })
  renderWithProviders(<JobFormDialog job={job} defaultTeamId={1} onClose={() => {}} />)
}
const save = () => userEvent.click(screen.getByRole('button', { name: '保存' }))

describe('JobFormDialog', () => {
  it('asks for the title and the base city before anything is sent', async () => {
    const create = vi.spyOn(jobApi, 'create')
    show()
    await save()
    expect(await screen.findByText('请填写职位标题')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText(/职位标题/), 'Java')
    await save()
    expect(await screen.findByText('请填写 Base')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('refuses a salary floor above the ceiling', async () => {
    const create = vi.spyOn(jobApi, 'create')
    show()
    await userEvent.type(screen.getByLabelText(/职位标题/), 'Java')
    await userEvent.type(screen.getByLabelText(/Base 城市/), '无锡')
    await userEvent.type(screen.getByLabelText('薪资下限'), '30')
    await userEvent.type(screen.getByLabelText('薪资上限'), '20')
    await save()
    expect(await screen.findByText('薪资下限不能大于上限')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('sends the rims defaults (department, hiring, one head) with what was typed', async () => {
    const create = vi.spyOn(jobApi, 'create').mockResolvedValue({ success: true, data: {} as Job })
    show()
    await userEvent.type(screen.getByLabelText(/职位标题/), '  Java  ')
    await userEvent.type(screen.getByLabelText(/Base 城市/), '无锡')
    await userEvent.type(screen.getByLabelText('薪资下限'), '15')
    await save()
    await waitFor(() => expect(create).toHaveBeenCalledWith({
      title: 'Java', department: '技术中心', project_team_id: 1, base_location: '无锡', job_description: '', status: '招聘中', headcount: 1,
      salary_min: 15, salary_max: null,
    }))
  })

  it('edits a job: the fields start as the job has them, and a cleared salary is sent as null', async () => {
    const update = vi.spyOn(jobApi, 'update').mockResolvedValue({ success: true, data: {} as Job })
    show({
      id: 8, title: 'Go', department: 'D', project_team_id: 2, base_location: '杭州', job_description: 'jd', status: '已结束', headcount: 3,
      salary_min: 10, salary_max: 20,
    } as Job)
    expect(screen.getByLabelText(/职位标题/)).toHaveValue('Go')
    await userEvent.clear(screen.getByLabelText('薪资上限'))
    await save()
    await waitFor(() => expect(update).toHaveBeenCalledWith(8, {
      title: 'Go', department: 'D', project_team_id: 2, base_location: '杭州', job_description: 'jd', status: '已结束', headcount: 3,
      salary_min: 10, salary_max: null,
    }))
  })
})
