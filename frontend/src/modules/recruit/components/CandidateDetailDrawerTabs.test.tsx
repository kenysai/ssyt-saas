import { afterEach, describe, expect, it, vi } from 'vitest'
import { useState } from 'react'
import { fireEvent, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { candidateApi, interviewApi, type CandidateDetail } from '../api'
import { examApi } from '../examApi'
import { CandidateDetailDrawer } from './CandidateDetailDrawer'

const detail = {
  id: 5, name: '张三', phone: '13800000000', email: null, current_status: '待约面', base_city: '杭州', job_id: 7, job_title: 'Java', project_team_id: 1, project_team_name: 'T',
  ai_match_score: 0, age: null, expected_salary: '', years_of_experience: null, source: '', analysis_status: 'none', interview_count: 0, created_at: '2026-10-01T00:00:00Z',
  deleted_at: null, rejection_reason: null, rejection_note: null, rejected_at: null, rejected_by_user_id: null, rejected_by_name: null, created_by_user_id: null,
  created_by_name: null, candidate_scope: 'pipeline', reserve_reason: null, reserve_direction: null, reserve_tags: null, reserve_note: null, reserved_at: null,
  reserved_by_name: null, has_active_duplicate: false, resume_text: 'RESUME BODY', stability_assessment: '', stability_qa: null, project_team_stability_template: [],
  job_salary_min: null, job_salary_max: null, job_description: null, updated_at: '2026-10-01T00:00:00Z',
  analysis_started_at: null, analysis_error: null, resume_file_name: null, has_resume_file: false,
  exam_score: null, exam_recommendation: null,
} as CandidateDetail

const mock = () => {
  vi.spyOn(candidateApi, 'get').mockResolvedValue({ success: true, data: detail })
  vi.spyOn(candidateApi, 'timeline').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(interviewApi, 'list').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(interviewApi, 'interviewerOptions').mockResolvedValue({ success: true, data: [] })
}

afterEach(() => vi.restoreAllMocks())

describe('CandidateDetailDrawer tabs', () => {
  it('opens on the interviews, with the stability assessment and the resume a click away', async () => {
    mock()
    renderWithProviders(<CandidateDetailDrawer candidateId={5} onClose={() => {}} />)
    expect(await screen.findByText(/尚无面试记录/)).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: '面试记录' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.queryByText('RESUME BODY')).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('tab', { name: '简历详情' }))
    expect(screen.getByText('RESUME BODY')).toBeInTheDocument()
    expect(screen.queryByText(/尚无面试记录/)).not.toBeInTheDocument()
    await userEvent.click(screen.getByRole('tab', { name: '稳定性评估' }))
    expect(screen.queryByText('RESUME BODY')).not.toBeInTheDocument()
  })

  it('can be asked to open on another tab', async () => {
    mock()
    renderWithProviders(<CandidateDetailDrawer candidateId={5} onClose={() => {}} initialTab="resume" />)
    expect(await screen.findByText('RESUME BODY')).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: '简历详情' })).toHaveAttribute('aria-selected', 'true')
  })

  it('starts on the asked tab again when it is closed and opened for a candidate', async () => {
    mock()
    function Harness() {
      const [id, setId] = useState<number | null>(5)
      return (
        <>
          <button data-testid="toggle" onClick={() => setId((v) => (v == null ? 5 : null))} />
          <CandidateDetailDrawer candidateId={id} onClose={() => {}} />
        </>
      )
    }
    renderWithProviders(<Harness />)
    await userEvent.click(await screen.findByRole('tab', { name: '简历详情' }))
    expect(screen.getByRole('tab', { name: '简历详情' })).toHaveAttribute('aria-selected', 'true')
    fireEvent.click(screen.getByTestId('toggle')) // closed
    fireEvent.click(screen.getByTestId('toggle')) // opened for the same candidate again
    expect(await screen.findByRole('tab', { name: '面试记录' })).toHaveAttribute('aria-selected', 'true')
  })

  it('has a written-exam tab after the resume and before the offer, that shows the exams of the candidate', async () => {
    mock()
    const list = vi.spyOn(examApi, 'list').mockResolvedValue({ success: true, data: [] })
    renderWithProviders(<CandidateDetailDrawer candidateId={5} onClose={() => {}} />)
    const tabs = (await screen.findAllByRole('tab')).map((t) => t.textContent)
    expect(tabs).toEqual(['面试记录', '稳定性评估', 'AI 评估', '简历详情', '笔试', 'Offer 管理'])
    expect(list).not.toHaveBeenCalled() // read when the tab is opened
    await userEvent.click(screen.getByRole('tab', { name: '笔试' }))
    expect(await screen.findByText(/还没有笔试/)).toBeInTheDocument()
    expect(list).toHaveBeenCalledWith(5)
  })
})
