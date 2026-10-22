import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { candidateApi, type CandidateDetail, type IntakeEvent } from '../api'
import { AIEvaluationPanel } from './AIEvaluationPanel'

afterEach(() => vi.restoreAllMocks())

const scored = {
  id: 4, name: '张三', analysis_status: 'done', ai_match_score: 82, resume_text: 'x',
  ai_parsed_info: { total_score: 82, dimensions: { tech_match: 90, background_match: 70, stability_match: 85 }, core_advantages: ['Go 专家'], risk_warnings: ['换工作频繁'], interview_suggestions: '问项目' },
  ai_mandatory_check: { passed: false, items: [{ requirement: '5 年 Go', met: false, evidence: '只有 2 年' }, { requirement: '本科', met: true, evidence: '本科毕业' }], summary: '经验不足' },
  skill_assessment: [{ skill: 'Go', level: '精通' }],
} as unknown as CandidateDetail

const show = (c: Partial<CandidateDetail> = {}, canEdit = true) => {
  const onChanged = vi.fn()
  renderWithProviders(<AIEvaluationPanel candidate={{ ...scored, ...c } as CandidateDetail} canEdit={canEdit} onChanged={onChanged} />)
  return { onChanged }
}

describe('AIEvaluationPanel', () => {
  it('shows the four scores, strengths, risks, the verdict table with evidence, the advice and the skills', () => {
    show()
    expect(screen.getByText('综合匹配度').parentElement).toHaveTextContent('82')
    expect(screen.getByText('技术匹配').parentElement).toHaveTextContent('90')
    expect(screen.getByText('Go 专家')).toBeInTheDocument()
    expect(screen.getByText('换工作频繁')).toBeInTheDocument()
    expect(screen.getByText('未通过')).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /5 年 Go 不满足 只有 2 年/ })).toBeInTheDocument()
    expect(screen.getByRole('row', { name: /本科 满足 本科毕业/ })).toBeInTheDocument()
    expect(screen.getByText('经验不足')).toBeInTheDocument()
    expect(screen.getByText('问项目')).toBeInTheDocument()
    expect(screen.getByText('Go · 精通')).toBeInTheDocument()
  })

  it('says the JD named no must-have condition when the verdict has no items', () => {
    show({ ai_mandatory_check: {} } as never)
    expect(screen.getByText('JD 未识别到必备条件')).toBeInTheDocument()
  })

  it('shows empty places, not a crash, for a candidate that was never analysed or whose JSON is of another shape', () => {
    show({ analysis_status: 'none', ai_match_score: 0, ai_parsed_info: 'oops', ai_mandatory_check: [], skill_assessment: 7 } as never)
    expect(screen.getByText('暂无 AI 优势数据')).toBeInTheDocument()
    expect(screen.getByText('暂无 AI 风险数据')).toBeInTheDocument()
    expect(screen.getByText('暂无')).toBeInTheDocument()
    expect(screen.queryByText('技能')).not.toBeInTheDocument()
  })

  it('rescores through the stream, shows what the model writes, refreshes the record and says it is done', async () => {
    let finish: () => void = () => {}
    const spy = vi.spyOn(candidateApi, 'rescoreStream').mockImplementation((_id, onEvent) => new Promise<void>((resolve) => {
      onEvent({ stage: 'open' }); onEvent({ stage: 'delta', text: '{"total_score"', total_len: 14 })
      finish = () => { onEvent({ stage: 'done' } as IntakeEvent); onEvent({ stage: 'saved', total_score: 90 }); resolve() }
    }))
    const { onChanged } = show()
    await userEvent.click(screen.getByRole('button', { name: '重新评分' }))
    expect(spy).toHaveBeenCalledWith(4, expect.any(Function), expect.any(AbortSignal))
    expect(await screen.findByRole('button', { name: '评分中...' })).toBeDisabled()
    expect(screen.getByTestId('stream-text')).toHaveTextContent('{"total_score"')
    finish()
    expect(await screen.findByText('评分已更新')).toBeInTheDocument()
    expect(onChanged).toHaveBeenCalledOnce()
    expect(screen.getByRole('button', { name: '重新评分' })).toBeEnabled()
  })

  it('says a failed rescore left the old result, with the reason of the stream', async () => {
    vi.spyOn(candidateApi, 'rescoreStream').mockImplementation(async (_id, onEvent) => {
      onEvent({ stage: 'open' }); onEvent({ stage: 'error', code: 'RECRUIT_AI_EMPTY' })
    })
    show()
    await userEvent.click(screen.getByRole('button', { name: '重新评分' }))
    expect(await screen.findByText('评分失败，原有结果未改动')).toBeInTheDocument()
    expect(screen.getByText('两次尝试 AI 都返回空结果，建议稍后重试')).toBeInTheDocument()
    expect(screen.getByText('Go 专家')).toBeInTheDocument() // what was there is still shown
  })

  it('tells that the analysis is running and does not offer the rescore meanwhile (the server refuses it with a 409)', () => {
    show({ analysis_status: 'analyzing' })
    expect(screen.getByText(/分析大师正在后台分析/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重新评分' })).toBeDisabled()
  })

  it('has no rescore button for who cannot edit', () => {
    show({}, false)
    expect(screen.queryByRole('button', { name: '重新评分' })).not.toBeInTheDocument()
  })

  it('tells the stream that came back refused (a 409 in progress)', async () => {
    vi.spyOn(candidateApi, 'rescoreStream').mockRejectedValue(Object.assign(new Error('x'), { response: { status: 409, data: { success: false, error: { code: 'RECRUIT_ANALYSIS_IN_PROGRESS' } } } }))
    show()
    await userEvent.click(screen.getByRole('button', { name: '重新评分' }))
    expect(await screen.findByText('候选人正在分析中，请等分析完成后再操作')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('button', { name: '重新评分' })).toBeEnabled())
  })
})
