import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { districtApi, type District } from '@/modules/district/api'
import { jobApi, teamApi, type Job, type ProjectTeam } from '../api'
import { JobFormDialog } from './JobFormDialog'

const teams = [{ id: 1, name: '蚂蚁CMS' }, { id: 2, name: '巴西支付' }] as ProjectTeam[]

// The 省-市 dictionary as the API answers it: a province with its cities, and a municipality that is a leaf.
const districts: District[] = [
  { code: '310000', name: '上海', level: 1, parent_code: null },
  { code: '320000', name: '江苏', level: 1, parent_code: null },
  { code: '320200', name: '无锡', level: 2, parent_code: '320000' },
]

beforeEach(() => {
  vi.spyOn(districtApi, 'list').mockResolvedValue({ success: true, data: districts })
})
afterEach(() => vi.restoreAllMocks())

const show = (job?: Job) => {
  vi.spyOn(teamApi, 'list').mockResolvedValue({ success: true, data: teams })
  renderWithProviders(<JobFormDialog job={job} defaultTeamId={1} onClose={() => {}} />)
}
const save = () => userEvent.click(screen.getByRole('button', { name: '保存' }))

// The Base城市 control: the 省-市 picker, and the box 其他（手填）opens under it. The two are named apart on purpose
// (Base 城市 / 其他城市), so neither is ever mistaken for the other.
const cityPicker = () => screen.getByRole('combobox', { name: 'Base 城市' })
const cityText = () => screen.getByRole('textbox', { name: '其他城市' })
// What the picker shows: the chosen name lives in the box around its input.
const cityBox = () => cityPicker().closest('.ant-cascader') as HTMLElement
// The open panel of the picker: a portal, so it is found on the document.
const cityPanel = () => document.querySelector('.ant-cascader-dropdown:not(.ant-select-dropdown-hidden)') as HTMLElement
// Picking a district by name: 江苏 is a province (its cities open beside it), 上海 an answer on its own.
const pickCity = async (...names: string[]) => {
  if (cityPicker().getAttribute('aria-expanded') !== 'true') await userEvent.click(cityPicker())
  for (const name of names) await userEvent.click(await within(cityPanel()).findByTitle(name))
}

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
    await pickCity('其他（手填）')
    await userEvent.type(cityText(), '无锡')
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
    await pickCity('其他（手填）')
    await userEvent.type(cityText(), '无锡')
    await userEvent.type(screen.getByLabelText('薪资下限'), '15')
    await save()
    await waitFor(() => expect(create).toHaveBeenCalledWith({
      title: 'Java', department: '技术中心', project_team_id: 1, base_location: '无锡', job_description: '', status: '招聘中', headcount: 1,
      salary_min: 15, salary_max: null,
    }))
  })

  it('sends the district picked from 省 → 市 as its code, and no text beside it', async () => {
    const create = vi.spyOn(jobApi, 'create').mockResolvedValue({ success: true, data: {} as Job })
    show()
    await userEvent.type(screen.getByLabelText(/职位标题/), 'Java')
    await pickCity('江苏', '无锡')
    expect(cityBox()).toHaveTextContent('江苏 / 无锡')
    // a code is the answer: the box for 其他（手填）is gone
    expect(screen.queryByRole('textbox', { name: '其他城市' })).not.toBeInTheDocument()
    await save()
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ title: 'Java', district_code: '320200' })))
    expect(create.mock.calls[0][0]).not.toHaveProperty('base_location')
  })

  it('stops at the province for a municipality, and starts an edit from the district the job has', async () => {
    const update = vi.spyOn(jobApi, 'update').mockResolvedValue({ success: true, data: {} as Job })
    show({
      id: 8, title: 'Go', department: 'D', project_team_id: 2, base_location: '', district_code: '320200', district_name: '江苏 / 无锡',
      job_description: 'jd', status: '已结束', headcount: 3, salary_min: 10, salary_max: 20,
    } as Job)
    // the picker draws the name of the code once the dictionary has arrived
    await waitFor(() => expect(cityBox()).toHaveTextContent('江苏 / 无锡'))
    await pickCity('上海')
    expect(cityBox()).toHaveTextContent('上海')
    await save()
    await waitFor(() => expect(update).toHaveBeenCalledWith(8, expect.objectContaining({ district_code: '310000' })))
    expect(update.mock.calls[0][1]).not.toHaveProperty('base_location')
  })

  it('edits a job: the fields start as the job has them, and a cleared salary is sent as null', async () => {
    const update = vi.spyOn(jobApi, 'update').mockResolvedValue({ success: true, data: {} as Job })
    show({
      id: 8, title: 'Go', department: 'D', project_team_id: 2, base_location: '杭州', job_description: 'jd', status: '已结束', headcount: 3,
      salary_min: 10, salary_max: 20,
    } as Job)
    expect(screen.getByLabelText(/职位标题/)).toHaveValue('Go')
    // a city that is not a district stays in the box for 其他（手填）
    expect(cityText()).toHaveValue('杭州')
    await userEvent.clear(screen.getByLabelText('薪资上限'))
    await save()
    await waitFor(() => expect(update).toHaveBeenCalledWith(8, {
      title: 'Go', department: 'D', project_team_id: 2, base_location: '杭州', job_description: 'jd', status: '已结束', headcount: 3,
      salary_min: 10, salary_max: null,
    }))
  })
})
