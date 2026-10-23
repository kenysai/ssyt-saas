import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import type { DuplicateMatch } from '@/modules/recruit/api'
import { CandidateEmployeeBanner } from './CandidateEmployeeBanner'

const block: DuplicateMatch = { visible: true, employee_id: 12, employee_no: 'BD0012', name: '李雷', status: 'active', reasons: ['phone'], block: true }
const confirm: DuplicateMatch = { visible: true, employee_id: 13, employee_no: 'BD0013', name: '韩梅梅', status: 'resigned', reasons: ['name_company'], block: false }

const show = (over: Partial<Parameters<typeof CandidateEmployeeBanner>[0]> = {}) => {
  const props = {
    candidateName: '王小明', dropped: [], matches: [], confirmDuplicates: false, onConfirmDuplicatesChange: vi.fn(),
    canMarkOnboarded: true, markOnboarded: false, onMarkOnboardedChange: vi.fn(), salary: 18000, writeSalary: false,
    onWriteSalaryChange: vi.fn(), salaryElsewhere: false, onLink: vi.fn(), linking: false, ...over,
  }
  renderWithProviders(<CandidateEmployeeBanner {...props} />)
  return props
}

describe('CandidateEmployeeBanner', () => {
  it('says whose offer the form is filled from, with the three switches', () => {
    show()
    expect(screen.getByText(/根据候选人「王小明」的已接受 Offer 预填/)).toBeInTheDocument()
    expect(screen.getByRole('checkbox', { name: '同时标记候选人为已入职' })).not.toBeChecked()
    expect(screen.getByRole('checkbox', { name: /同时把 Offer 月薪（18,000 元\/月）写入 HR 资料/ })).not.toBeChecked()
  })

  it('shows no salary switch without the permission, and says who can enter the pay', () => {
    show({ salary: null, salaryElsewhere: true })
    expect(screen.queryByRole('checkbox', { name: /月薪/ })).not.toBeInTheDocument()
    expect(screen.getByText(/请由有「查看敏感信息」权限的人在员工详情里录入/)).toBeInTheDocument()
  })

  it('offers the onboarded switch only to a candidate that is still waiting to onboard', () => {
    show({ canMarkOnboarded: false })
    expect(screen.queryByRole('checkbox', { name: '同时标记候选人为已入职' })).not.toBeInTheDocument()
  })

  it('reports the switches', async () => {
    const p = show()
    await userEvent.click(screen.getByRole('checkbox', { name: '同时标记候选人为已入职' }))
    await userEvent.click(screen.getByRole('checkbox', { name: /写入 HR 资料/ }))
    expect(p.onMarkOnboardedChange).toHaveBeenCalledWith(true)
    expect(p.onWriteSalaryChange).toHaveBeenCalledWith(true)
  })

  it('names what could not be taken from the offer', () => {
    show({ dropped: [{ field: 'workplace_id', reason: 'workplace_unavailable' }, { field: 'project_id', reason: 'project_unavailable' }] })
    expect(screen.getByText('以下内容没能从 Offer 带入，请手动选择：职场、项目')).toBeInTheDocument()
  })

  it('a blocking match names the employee and the way out is to link to them', async () => {
    const p = show({ matches: [block] })
    expect(screen.getByText(/不能再创建一个/)).toBeInTheDocument()
    expect(screen.getByText(/李雷 \(BD0012\) · 在职 · 手机号相同/)).toBeInTheDocument()
    expect(screen.queryByRole('checkbox', { name: '我确认这不是同一个人' })).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '关联到该员工' }))
    expect(p.onLink).toHaveBeenCalledWith(12)
  })

  it('a match that only asks for confirmation has a checkbox to confirm', async () => {
    const p = show({ matches: [confirm] })
    expect(screen.getByText(/韩梅梅 \(BD0013\) · 已离职 · 姓名和公司相同/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('checkbox', { name: '我确认这不是同一个人' }))
    expect(p.onConfirmDuplicatesChange).toHaveBeenCalledWith(true)
  })

  it('an employee outside the data scope is not named and cannot be linked to', () => {
    show({ matches: [{ visible: false, reasons: ['phone'], block: true }] })
    expect(screen.getByText(/系统里可能已有此人/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '关联到该员工' })).not.toBeInTheDocument()
  })

  it('disables the link buttons while linking', () => {
    show({ matches: [block], linking: true })
    expect(screen.getByRole('button', { name: '关联到该员工' })).toBeDisabled()
  })
})
