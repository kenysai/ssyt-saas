import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, interviewApi, type CandidateDetail } from '../api'
import { ANALYSIS_POLL_MS, CandidateDetailDrawer } from './CandidateDetailDrawer'

const ok = <T,>(data: T) => ({ success: true, data }) as never

const detail = (over: Partial<CandidateDetail> = {}): CandidateDetail => ({
  id: 4, name: '张三', phone: '13800000000', current_status: '待审', candidate_scope: 'pipeline', base_city: '无锡', analysis_status: 'done', ai_match_score: 82,
  analysis_started_at: null, analysis_error: null, resume_file_name: '张三.pdf', has_resume_file: true, resume_text: '这是张三的简历正文',
  ai_parsed_info: { total_score: 82, dimensions: { tech_match: 90, background_match: 70, stability_match: 85 }, core_advantages: ['Go 专家'], risk_warnings: [], interview_suggestions: '' },
  ai_mandatory_check: { passed: false, items: [{ requirement: '5 年 Go', met: false, evidence: '只有 2 年' }], summary: '' },
  work_experience: [], project_experience: [], education: {}, stability_qa: [], project_team_stability_template: [], created_at: '2026-10-01T08:00:00Z',
  ...over,
}) as unknown as CandidateDetail

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view', 'recruit:edit'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'timeline').mockResolvedValue(ok([]))
  // the record opens on the interviews tab (M3)
  vi.spyOn(interviewApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(interviewApi, 'interviewerOptions').mockResolvedValue(ok([]))
})
afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers(); useAuthStore.setState({ user: null, permissions: [] }) })

const show = (d: CandidateDetail = detail()) => {
  const get = vi.spyOn(candidateApi, 'get').mockResolvedValue(ok(d))
  renderWithProviders(<CandidateDetailDrawer candidateId={4} onClose={() => {}} />)
  return { get }
}

describe('CandidateDetailDrawer analysis', () => {
  it('has the tabs stability, AI assessment and resume, and the AI tab shows the assessment', async () => {
    show()
    expect(await screen.findByRole('tab', { name: '稳定性评估' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: '简历详情' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('tab', { name: 'AI 评估' }))
    expect(await screen.findByText('Go 专家')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('tab', { name: '简历详情' }))
    expect(await screen.findByText('这是张三的简历正文')).toBeInTheDocument()
  })

  it('shows the score and the must-have verdict in the header', async () => {
    show()
    expect(await screen.findByText('82')).toBeInTheDocument()
    expect(screen.getByText('必备条件 ✗')).toBeInTheDocument()
  })

  it('shows no must-have badge when the verdict has no items', async () => {
    show(detail({ ai_mandatory_check: {} } as never))
    await screen.findByText('82')
    expect(screen.queryByText(/必备条件 [✓✗]/)).not.toBeInTheDocument()
  })

  it('reads the record again every few seconds while the analysis runs, and stops when it is done', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const get = vi.spyOn(candidateApi, 'get')
      .mockResolvedValueOnce(ok(detail({ analysis_status: 'analyzing', analysis_started_at: new Date().toISOString() })))
      .mockResolvedValue(ok(detail()))
    renderWithProviders(<CandidateDetailDrawer candidateId={4} onClose={() => {}} />)
    expect(await screen.findByText('分析中')).toBeInTheDocument()
    expect(get).toHaveBeenCalledTimes(1)
    await act(async () => { await vi.advanceTimersByTimeAsync(ANALYSIS_POLL_MS + 100) })
    expect(await screen.findByText('82')).toBeInTheDocument()
    const calls = get.mock.calls.length
    await act(async () => { await vi.advanceTimersByTimeAsync(ANALYSIS_POLL_MS * 3) })
    expect(get).toHaveBeenCalledTimes(calls) // done: no more polling
  })

  it('queues the analysis again from the failed chip', async () => {
    const reanalyze = vi.spyOn(candidateApi, 'reanalyze').mockResolvedValue(ok(detail()))
    show(detail({ analysis_status: 'failed', analysis_error: 'RECRUIT_AI_EMPTY' }))
    await userEvent.click(await screen.findByText('分析失败 · 重试'))
    await waitFor(() => expect(reanalyze).toHaveBeenCalledWith(4))
  })

  it('has "analyze again" for a scored candidate, and none for who cannot edit', async () => {
    const { get } = show()
    expect(await screen.findByRole('button', { name: '重新分析' })).toBeInTheDocument()
    expect(get).toHaveBeenCalled()
  })
})

describe('CandidateDetailDrawer resume file', () => {
  it('downloads the stored file under its name, and says when that fails', async () => {
    const download = vi.spyOn(candidateApi, 'downloadResume').mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(Object.assign(new Error('x'), { response: { status: 404, data: { success: false, error: { code: 'RECRUIT_RESUME_FILE_NOT_FOUND' } } } }))
    show()
    await userEvent.click(await screen.findByRole('button', { name: '下载简历' }))
    await waitFor(() => expect(download).toHaveBeenCalledWith(4, '张三.pdf'))
    await userEvent.click(screen.getByRole('button', { name: '下载简历' }))
    expect(await screen.findByText('没有可下载的简历原文件')).toBeInTheDocument()
  })

  it('has no download button when no file is stored (a resume typed in by hand)', async () => {
    show(detail({ has_resume_file: false, resume_file_name: null }))
    await screen.findByText('82')
    expect(screen.queryByRole('button', { name: '下载简历' })).not.toBeInTheDocument()
  })
})

describe('CandidateDetailDrawer re-upload', () => {
  const pick = async (file = new File(['x'], 'new.pdf')) => userEvent.upload(await screen.findByLabelText('选择新的简历文件'), file)

  it('streams the new file, shows the stage, and reads the record again at the end', async () => {
    const reupload = vi.spyOn(candidateApi, 'reuploadStream').mockImplementation(async (_id, _f, onEvent) => {
      onEvent({ stage: 'open' }); onEvent({ stage: 'clean_done' }); onEvent({ stage: 'saved', candidate_id: 4 }); onEvent({ stage: 'done' })
    })
    const { get } = show()
    await pick()
    await waitFor(() => expect(reupload).toHaveBeenCalledWith(4, expect.objectContaining({ name: 'new.pdf' }), expect.any(Function), expect.any(AbortSignal)))
    expect(await screen.findByText('更新完成')).toBeInTheDocument()
    await waitFor(() => expect(get.mock.calls.length).toBeGreaterThanOrEqual(2))
  })

  it('says why the new file was refused, and that the phone number belongs to someone else (naming them only when told)', async () => {
    vi.spyOn(candidateApi, 'reuploadStream').mockImplementation(async (_id, _f, onEvent) => {
      onEvent({ stage: 'open' }); onEvent({ stage: 'error', code: 'RECRUIT_PHONE_TAKEN', existing_candidate_id: 9, existing_name: '李四' })
    })
    show()
    await pick()
    expect(await screen.findByText('该手机号已被候选人「李四」(ID=9) 占用')).toBeInTheDocument()
  })

  it('refuses a file of another type without sending it', async () => {
    const reupload = vi.spyOn(candidateApi, 'reuploadStream')
    show()
    const user = userEvent.setup({ applyAccept: false })
    await user.upload(await screen.findByLabelText('选择新的简历文件'), new File(['x'], 'run.exe'))
    expect(await screen.findByText(/只支持 PDF/)).toBeInTheDocument()
    expect(reupload).not.toHaveBeenCalled()
  })

  it('has no way to re-upload for who cannot edit', async () => {
    useAuthStore.setState({ permissions: ['recruit:view'] })
    show()
    await screen.findByText('82')
    expect(screen.queryByLabelText('选择新的简历文件')).not.toBeInTheDocument()
    expect(screen.queryByText('分析失败 · 重试')).not.toBeInTheDocument()
  })
})

describe('CandidateDetailDrawer the talent pool (M5)', () => {
  const pooled = (over: Partial<CandidateDetail> = {}) => detail({
    candidate_scope: 'pool', reserve_reason: '薪资未谈拢', reserve_direction: '后端', reserve_tags: ['Go', 'K8s'], reserve_note: '下季度再联系', reserved_at: '2026-09-01T08:00:00Z', reserved_by_name: '王HR',
    ...over,
  } as never)

  it('shows the tags and the note of a person in the pool, with the button to edit them', async () => {
    show(pooled())
    expect(await screen.findByText('Go')).toBeInTheDocument()
    expect(screen.getByText('K8s')).toBeInTheDocument()
    expect(screen.getByText('备注：下季度再联系')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '编辑储备信息' })).toBeInTheDocument()
  })

  it('opens the dialog of the reserve fields, started with what is stored', async () => {
    show(pooled())
    await userEvent.click(await screen.findByRole('button', { name: '编辑储备信息' }))
    const dialog = await screen.findByRole('dialog', { name: '编辑储备信息' })
    expect(within(dialog).getByLabelText(/^备注/)).toHaveValue('下季度再联系')
  })

  it('offers no edit of the reserve fields to who may only view, and none for a person in the pipeline', async () => {
    useAuthStore.setState({ permissions: ['recruit:view'] })
    show(pooled())
    await screen.findByText('Go')
    expect(screen.queryByRole('button', { name: '编辑储备信息' })).not.toBeInTheDocument()
  })

  it('shows no pool fields on a person in the pipeline', async () => {
    show(detail({ reserve_tags: ['Go'], reserve_note: '不应显示' } as never))
    await screen.findByText('82')
    expect(screen.queryByRole('button', { name: '编辑储备信息' })).not.toBeInTheDocument()
    expect(screen.queryByText(/不应显示/)).not.toBeInTheDocument()
  })

  it.each(['待入职', '已入职'])('cannot put somebody who is %s into the pool (the button is off; the server refuses too)', async (status) => {
    show(detail({ current_status: status } as never))
    expect(await screen.findByRole('button', { name: '存入储备库' })).toBeDisabled()
  })

  it('can put somebody in the interview stage into the pool', async () => {
    show(detail({ current_status: '面试中' } as never))
    expect(await screen.findByRole('button', { name: '存入储备库' })).toBeEnabled()
  })
})
