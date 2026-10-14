import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { candidateApi, type CandidateDetail } from '../api'
import { StabilityPanel } from './StabilityPanel'

const candidate = (over: Partial<CandidateDetail> = {}) =>
  ({
    id: 5, name: '张三', phone: '138', project_team_name: '蚂蚁CMS', job_title: 'Java', expected_salary: '', base_city: '杭州',
    project_team_stability_template: ['Q1', 'Q2'], stability_qa: null, stability_assessment: '', ...over,
  }) as CandidateDetail

afterEach(() => vi.restoreAllMocks())

describe('StabilityPanel', () => {
  it('with a template, lines the saved answers up with the questions and saves one row per question', async () => {
    const update = vi.spyOn(candidateApi, 'update').mockResolvedValue({ success: true, data: candidate() })
    renderWithProviders(<StabilityPanel canEdit candidate={candidate({ stability_qa: [{ question: 'Q2', answer: 'two' }] })} />)
    expect(screen.getByText('1. Q1')).toBeInTheDocument()
    expect(screen.getByText('未填写')).toBeInTheDocument() // Q1 has no answer yet
    expect(screen.getByText('two')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '编辑' }))
    await userEvent.type(screen.getByLabelText('Q1'), ' one ')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(5, { stability_qa: [{ question: 'Q1', answer: 'one' }, { question: 'Q2', answer: 'two' }] }))
  })

  it('with no answers yet, invites to start the Q&A', () => {
    renderWithProviders(<StabilityPanel canEdit candidate={candidate()} />)
    expect(screen.getByText(/已配置 2 个稳定性问题/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '开始问答' })).toBeInTheDocument()
  })

  it('without a template, keeps a free text', async () => {
    const update = vi.spyOn(candidateApi, 'update').mockResolvedValue({ success: true, data: candidate() })
    renderWithProviders(<StabilityPanel canEdit candidate={candidate({ project_team_stability_template: [] })} />)
    expect(screen.getByText(/未配置稳定性问题模板/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '开始问答' }))
    await userEvent.type(screen.getByLabelText('稳定性评估'), 'stable')
    await userEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(update).toHaveBeenCalledWith(5, { stability_assessment: 'stable' }))
  })

  it('cannot be edited by someone who may only view', () => {
    renderWithProviders(<StabilityPanel canEdit={false} candidate={candidate()} />)
    expect(screen.queryByRole('button', { name: '开始问答' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '编辑' })).not.toBeInTheDocument()
  })
})
