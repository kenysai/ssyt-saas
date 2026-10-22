import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { candidateApi, type CandidateDetail } from '../api'
import { ResumeDetailPanel } from './ResumeDetailPanel'

afterEach(() => vi.restoreAllMocks())

const full = {
  id: 4, name: '张三', analysis_status: 'done', resume_text: '张三的简历原文', created_by_name: '王HR', created_at: '2026-10-01T08:00:00Z',
  education: { history: [{ school: '清华大学', major: '计算机', degree: '硕士', period: '2015-2018', type: '非全日制' }] },
  work_experience: [{ company: 'A公司', period: '2018-2024', title: '后端', duties: '写 Go' }],
  project_experience: [{ name: '支付系统', period: '2022', description: '做支付', responsibilities: '负责核心', tech_stack: ['Go', 'Redis'] }],
} as unknown as CandidateDetail

const show = (c: Partial<CandidateDetail> = {}, canEdit = true) => {
  const onChanged = vi.fn()
  renderWithProviders(<ResumeDetailPanel candidate={{ ...full, ...c } as CandidateDetail} canEdit={canEdit} onChanged={onChanged} />)
  return { onChanged }
}

describe('ResumeDetailPanel', () => {
  it('shows education (with the part-time mark), work, projects with their stack, and the original text', () => {
    show()
    expect(screen.getByText('清华大学')).toBeInTheDocument()
    expect(screen.getByText('非全日制')).toBeInTheDocument()
    expect(screen.getByText('A公司')).toBeInTheDocument()
    expect(screen.getByText('写 Go')).toBeInTheDocument()
    expect(screen.getByText('支付系统')).toBeInTheDocument()
    expect(screen.getByText('Redis')).toBeInTheDocument()
    expect(screen.getByText('张三的简历原文')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重新解析' })).toBeInTheDocument()
  })

  it('offers "parse now" when nothing was structured, and the empty places say so', () => {
    show({ education: null, work_experience: null, project_experience: [] } as never)
    expect(screen.getByRole('button', { name: '立即 AI 解析' })).toBeInTheDocument()
    expect(screen.getByText('暂无结构化工作经历')).toBeInTheDocument()
    expect(screen.getByText('暂无结构化项目经历')).toBeInTheDocument()
  })

  it('does not throw on JSON of another shape', () => {
    show({ education: 'x', work_experience: { a: 1 }, project_experience: [null, 3, 'x'] } as never)
    expect(screen.getByText('暂无结构化工作经历')).toBeInTheDocument()
  })

  it('parses through the stream and refreshes, and on failure says the earlier content stays', async () => {
    const spy = vi.spyOn(candidateApi, 'parseStructureStream')
      .mockImplementationOnce(async (_id, onEvent) => { onEvent({ stage: 'open' }); onEvent({ stage: 'done' }); onEvent({ stage: 'saved', work_count: 1, project_count: 1 }) })
      .mockImplementationOnce(async (_id, onEvent) => { onEvent({ stage: 'open' }); onEvent({ stage: 'error', code: 'RECRUIT_AI_FAILED' }) })
    const { onChanged } = show()
    await userEvent.click(screen.getByRole('button', { name: '重新解析' }))
    expect(await screen.findByText('结构化解析已更新')).toBeInTheDocument()
    expect(onChanged).toHaveBeenCalledOnce()
    await userEvent.click(screen.getByRole('button', { name: '重新解析' }))
    expect(await screen.findByText('解析失败，原有内容未改动')).toBeInTheDocument()
    expect(screen.getByText('AI 调用失败，请稍后重试')).toBeInTheDocument()
    expect(spy).toHaveBeenCalledTimes(2)
    expect(screen.getByText('A公司')).toBeInTheDocument()
  })

  it('shows the analysis is running instead of the button, and nothing to press for who cannot edit', () => {
    show({ analysis_status: 'analyzing' })
    expect(screen.getByText(/分析大师后台分析中/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '重新解析' })).not.toBeInTheDocument()
  })

  it('has no parse button for who cannot edit, and without resume text there is nothing to parse', () => {
    show({}, false)
    expect(screen.queryByRole('button', { name: '重新解析' })).not.toBeInTheDocument()
  })

  it('says there is no resume text', () => {
    show({ resume_text: '', work_experience: [], project_experience: [] } as never)
    expect(screen.getByText('暂无简历内容')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '立即 AI 解析' })).toBeDisabled()
  })
})
