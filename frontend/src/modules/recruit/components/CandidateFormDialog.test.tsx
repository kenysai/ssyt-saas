import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { districtApi, type District } from '@/modules/district/api'
import { candidateApi, jobApi, type CandidateDetail } from '../api'
import { CandidateFormDialog } from './CandidateFormDialog'

// The 省-市 dictionary as the API answers it: a province with its cities, and a municipality that is a leaf.
const districts: District[] = [
  { code: '310000', name: '上海', level: 1, parent_code: null },
  { code: '330000', name: '浙江', level: 1, parent_code: null },
  { code: '330100', name: '杭州', level: 2, parent_code: '330000' },
  { code: '330600', name: '绍兴', level: 2, parent_code: '330000' },
]

beforeEach(() => {
  vi.spyOn(districtApi, 'list').mockResolvedValue({ success: true, data: districts })
})
afterEach(() => vi.restoreAllMocks())

const show = (candidate?: CandidateDetail) => {
  vi.spyOn(jobApi, 'list').mockResolvedValue({ success: true, data: [] })
  renderWithProviders(<CandidateFormDialog candidate={candidate} onClose={() => {}} />)
}

// The Base城市 control: the 省-市 picker, and the box 其他（手填）opens under it. The two are named apart on purpose
// (Base 城市 / 其他城市), so neither is ever mistaken for the other.
const cityPicker = () => screen.getByRole('combobox', { name: 'Base 城市' })
const cityText = () => screen.getByRole('textbox', { name: '其他城市' })
const cityBox = () => cityPicker().closest('.ant-cascader') as HTMLElement
const cityPanel = () => document.querySelector('.ant-cascader-dropdown:not(.ant-select-dropdown-hidden)') as HTMLElement
// Picking a district by name: 浙江 is a province (its cities open beside it), 上海 an answer on its own.
const pickCity = async (...names: string[]) => {
  if (cityPicker().getAttribute('aria-expanded') !== 'true') await userEvent.click(cityPicker())
  for (const name of names) await userEvent.click(await within(cityPanel()).findByTitle(name))
}

describe('CandidateFormDialog (new)', () => {
  it('needs a name, a phone and the resume text, and says which is missing', async () => {
    const create = vi.spyOn(candidateApi, 'create')
    show()
    await userEvent.click(screen.getByRole('button', { name: '创建' }))
    expect(await screen.findByText('姓名必填')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText(/姓名/), '张三')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))
    expect(await screen.findByText('手机号必填')).toBeInTheDocument()
    await userEvent.type(screen.getByLabelText(/手机号/), '13800000000')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))
    expect(await screen.findByText('简历内容不能为空')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('sends the trimmed fields, an empty city as "未知", and numbers as numbers', async () => {
    const create = vi.spyOn(candidateApi, 'create').mockResolvedValue({ success: true, data: { id: 1 } as CandidateDetail })
    show()
    await userEvent.type(screen.getByLabelText(/姓名/), ' 张三 ')
    await userEvent.type(screen.getByLabelText(/手机号/), '138 0000 0000')
    await userEvent.type(screen.getByLabelText('年龄'), '29')
    await userEvent.type(screen.getByLabelText(/简历内容/), ' resume ')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith({
      name: '张三', phone: '138 0000 0000', email: undefined, base_city: '未知', age: 29, years_of_experience: null,
      expected_salary: '', source: '', job_id: null, resume_text: 'resume',
    }))
  })

  it('sends the district picked from 省 → 市 as its code, and no text beside it', async () => {
    const create = vi.spyOn(candidateApi, 'create').mockResolvedValue({ success: true, data: { id: 1 } as CandidateDetail })
    show()
    await userEvent.type(screen.getByLabelText(/姓名/), '张三')
    await userEvent.type(screen.getByLabelText(/手机号/), '13800000000')
    await userEvent.type(screen.getByLabelText(/简历内容/), 'resume')
    await pickCity('浙江', '杭州')
    expect(cityBox()).toHaveTextContent('浙江 / 杭州')
    // a code is the answer: the box for 其他（手填）is gone
    expect(screen.queryByRole('textbox', { name: '其他城市' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '创建' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ name: '张三', district_code: '330100' })))
    expect(create.mock.calls[0][0]).not.toHaveProperty('base_city')
  })

  it('takes a city outside the dictionary as 其他（手填）, trimmed and without a code', async () => {
    const create = vi.spyOn(candidateApi, 'create').mockResolvedValue({ success: true, data: { id: 1 } as CandidateDetail })
    show()
    await userEvent.type(screen.getByLabelText(/姓名/), '张三')
    await userEvent.type(screen.getByLabelText(/手机号/), '13800000000')
    await userEvent.type(screen.getByLabelText(/简历内容/), 'resume')
    await pickCity('其他（手填）')
    await userEvent.type(cityText(), '  火星基地 ')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))
    await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ base_city: '火星基地' })))
    expect(create.mock.calls[0][0]).not.toHaveProperty('district_code')
  })
})

describe('CandidateFormDialog (edit)', () => {
  const existing = {
    id: 4, name: '李四', phone: '139', email: 'a@b.c', base_city: '上海', job_id: null, age: null, years_of_experience: 3,
    expected_salary: '20K', source: 'BOSS直聘', candidate_scope: 'pool', job_title: null,
  } as CandidateDetail

  it('starts with the record, has no resume box, and keeps a talent-pool candidate off the job list', async () => {
    const update = vi.spyOn(candidateApi, 'update').mockResolvedValue({ success: true, data: existing })
    show(existing)
    expect(screen.getByLabelText(/姓名/)).toHaveValue('李四')
    expect(screen.queryByLabelText(/简历内容/)).not.toBeInTheDocument()
    expect(screen.getByText('储备库中的候选人不能关联职位，请使用「激活到岗位」')).toBeInTheDocument()
    await userEvent.clear(screen.getByLabelText('邮箱'))
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(4, {
      name: '李四', phone: '139', email: null, base_city: '上海', age: null, years_of_experience: 3, expected_salary: '20K', source: 'BOSS直聘',
    }))
  })

  it('starts an edit from the district the candidate has, and sends the new one as a code', async () => {
    const update = vi.spyOn(candidateApi, 'update').mockResolvedValue({ success: true, data: existing })
    show({ ...existing, base_city: '', district_code: '330100', district_name: '浙江 / 杭州' })
    // the picker draws the name of the code once the dictionary has arrived
    await waitFor(() => expect(cityBox()).toHaveTextContent('浙江 / 杭州'))
    await pickCity('绍兴')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(4, expect.objectContaining({ district_code: '330600' })))
    expect(update.mock.calls[0][1]).not.toHaveProperty('base_city')
  })
})

describe('CandidateFormDialog phone conflict', () => {
  const taken = (body: object) => Object.assign(new Error('Request failed'), { response: { status: 409, data: { success: false, error: body } } })
  const fillAndCreate = async () => {
    await userEvent.type(screen.getByLabelText(/姓名/), '张三')
    await userEvent.type(screen.getByLabelText(/手机号/), '13800000000')
    await userEvent.type(screen.getByLabelText(/简历内容/), 'resume')
    await userEvent.click(screen.getByRole('button', { name: '创建' }))
  }

  it('names the holder when the server does', async () => {
    vi.spyOn(candidateApi, 'create').mockRejectedValue(
      taken({ code: 'RECRUIT_PHONE_TAKEN', message: 'x', details: { conflict: { id: 9, name: '李四', phone: '13800000000' } } }),
    )
    show()
    await fillAndCreate()
    expect(await screen.findByText('手机号 13800000000 已被候选人「李四」(ID=9) 占用')).toBeInTheDocument()
  })

  it('shows the generic wording when the holder is outside the data scope and the server sends no details', async () => {
    vi.spyOn(candidateApi, 'create').mockRejectedValue(taken({ code: 'RECRUIT_PHONE_TAKEN', message: '该手机号已被占用' }))
    show()
    await fillAndCreate()
    expect(await screen.findByText('该手机号已被占用')).toBeInTheDocument()
    expect(screen.queryByText(/undefined|ID=/)).not.toBeInTheDocument()
  })

  it('does the same when an edit is refused', async () => {
    vi.spyOn(candidateApi, 'update').mockRejectedValue(taken({ code: 'RECRUIT_PHONE_TAKEN', message: 'server wording' }))
    show({ id: 4, name: '李四', phone: '139', email: null, base_city: '上海', job_id: null, age: null, years_of_experience: null, expected_salary: '', source: '', candidate_scope: 'main', job_title: null } as unknown as CandidateDetail)
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(await screen.findByText('该手机号已被占用')).toBeInTheDocument()
  })
})
