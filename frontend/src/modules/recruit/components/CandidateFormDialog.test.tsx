import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { candidateApi, jobApi, type CandidateDetail } from '../api'
import { CandidateFormDialog } from './CandidateFormDialog'

afterEach(() => vi.restoreAllMocks())

const show = (candidate?: CandidateDetail) => {
  vi.spyOn(jobApi, 'list').mockResolvedValue({ success: true, data: [] })
  renderWithProviders(<CandidateFormDialog candidate={candidate} onClose={() => {}} />)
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
})
