import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { candidateApi, jobApi, teamApi, type CandidateListItem } from '../api'
import { CandidateListPage, LIST_POLL_MS } from './CandidateListPage'

const ok = <T,>(data: T) => ({ success: true, data }) as never
const row = (over: Partial<CandidateListItem>): CandidateListItem => ({
  id: 1, name: '张三', phone: '138', current_status: '待审', analysis_status: 'done', ai_match_score: 82, job_title: '后端', project_team_name: '云图组', base_city: '无锡', expected_salary: '',
  interview_count: 0, created_at: '2026-10-01T00:00:00Z', deleted_at: null, has_active_duplicate: false, analysis_started_at: null, analysis_error: null,
  ai_parsed_info: null, ai_mandatory_check: null, ...over,
}) as unknown as CandidateListItem
const page = (items: CandidateListItem[]) => ok({ items, total: items.length, page: 1, page_size: 20 })

beforeEach(() => {
  useAuthStore.setState({ permissions: ['recruit:view', 'recruit:edit'], user: { user_id: 'u', name: 'u', roles: [] } })
  vi.spyOn(candidateApi, 'creatorOptions').mockResolvedValue(ok([]))
  vi.spyOn(jobApi, 'list').mockResolvedValue(ok([]))
  vi.spyOn(teamApi, 'list').mockResolvedValue(ok([]))
})
afterEach(() => { vi.restoreAllMocks(); vi.useRealTimers(); useAuthStore.setState({ user: null, permissions: [] }) })

describe('CandidateListPage resume intake', () => {
  it('opens the upload dialog from "录入候选人", with the manual form as a link inside it', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([]))
    renderWithProviders(<CandidateListPage />)
    await userEvent.click(await screen.findByRole('button', { name: '录入候选人' }))
    expect(await screen.findByText('录入候选人 · AI 简历入库')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '手动录入' }))
    expect(await screen.findByLabelText(/简历内容/)).toBeInTheDocument() // the M1 form
    expect(screen.queryByText('录入候选人 · AI 简历入库')).not.toBeInTheDocument()
  })

  it('opens the batch dialog from its own button, which comes after refresh and before the main action', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([]))
    renderWithProviders(<CandidateListPage />)
    const buttons = (await screen.findAllByRole('button')).map((b) => b.getAttribute('aria-label') || b.textContent)
    const refresh = buttons.indexOf('刷新'), batch = buttons.indexOf('导入'), create = buttons.indexOf('录入候选人')
    expect(refresh).toBeGreaterThan(-1)
    expect(batch).toBeGreaterThan(refresh)
    expect(create).toBeGreaterThan(batch)
    await userEvent.click(screen.getByRole('button', { name: '导入' }))
    expect(await screen.findByText('批量导入简历')).toBeInTheDocument()
  })

  it('has neither button for who cannot edit', async () => {
    useAuthStore.setState({ permissions: ['recruit:view'] })
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([]))
    renderWithProviders(<CandidateListPage />)
    await screen.findByRole('button', { name: '刷新' })
    expect(screen.queryByRole('button', { name: '导入' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '录入候选人' })).not.toBeInTheDocument()
  })
})

describe('CandidateListPage batch actions', () => {
  it('writes into the pool what the dialog\u2019s own form holds', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([row({ id: 9 })]))
    const toPool = vi.spyOn(candidateApi, 'toPool').mockResolvedValue(ok(null))
    renderWithProviders(<CandidateListPage />)
    await screen.findByText('张三')
    await userEvent.click(screen.getAllByRole('checkbox')[0]) // every row on the page
    await userEvent.click(screen.getByRole('button', { name: '批量转入人才库' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('combobox', { name: '方向' }))
    await userEvent.click(await screen.findByText('前端', { selector: '.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option-content' }))
    await userEvent.type(within(dialog).getByLabelText('标签（逗号分隔，可跳过）'), 'Go, K8s')
    await userEvent.type(within(dialog).getByLabelText('备注（可选）'), ' 适当时联系 ')
    await userEvent.click(within(dialog).getByRole('button', { name: '存入储备库' }))
    await waitFor(() => expect(toPool).toHaveBeenCalledWith(9, { direction: '前端', reason: '', tags: ['Go', 'K8s'], note: '适当时联系' }))
  })
})

describe('CandidateListPage analysis column', () => {
  it('shows each row by its analysis state: score, analysing, failed (with retry), never analysed', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([
      row({ id: 1, name: '甲', analysis_status: 'done', ai_match_score: 91 }),
      row({ id: 2, name: '乙', analysis_status: 'analyzing', analysis_started_at: new Date().toISOString() }),
      row({ id: 3, name: '丙', analysis_status: 'failed', analysis_error: 'RECRUIT_AI_FAILED' }),
      row({ id: 4, name: '丁', analysis_status: 'none', ai_match_score: 0 }),
    ]))
    renderWithProviders(<CandidateListPage />)
    expect(await screen.findByText('91')).toBeInTheDocument()
    expect(screen.getByText('分析中')).toBeInTheDocument()
    expect(screen.getByText('分析失败 · 重试')).toBeInTheDocument()
  })

  it('queues the analysis again from a failed row', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([row({ id: 3, name: '丙', analysis_status: 'failed' })]))
    const reanalyze = vi.spyOn(candidateApi, 'reanalyze').mockResolvedValue(ok({ id: 3 }))
    renderWithProviders(<CandidateListPage />)
    await userEvent.click(await screen.findByText('分析失败 · 重试'))
    await waitFor(() => expect(reanalyze).toHaveBeenCalledWith(3))
  })

  it('shows the assessment on hovering a score', async () => {
    vi.spyOn(candidateApi, 'list').mockResolvedValue(page([row({
      ai_parsed_info: { total_score: 82, dimensions: { tech_match: 90 }, core_advantages: ['Go 专家'], risk_warnings: [], interview_suggestions: '' },
    })]))
    renderWithProviders(<CandidateListPage />)
    await userEvent.hover(await screen.findByText('82'))
    expect(await screen.findByText('Go 专家')).toBeInTheDocument()
  })

  it('reads the list again while a row is being analysed and the score appears by itself, then stops', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const list = vi.spyOn(candidateApi, 'list')
      .mockResolvedValueOnce(page([row({ analysis_status: 'analyzing', analysis_started_at: new Date().toISOString() })]))
      .mockResolvedValue(page([row({ analysis_status: 'done', ai_match_score: 77 })]))
    renderWithProviders(<CandidateListPage />)
    expect(await screen.findByText('分析中')).toBeInTheDocument()
    await act(async () => { await vi.advanceTimersByTimeAsync(LIST_POLL_MS + 100) })
    expect(await screen.findByText('77')).toBeInTheDocument()
    const calls = list.mock.calls.length
    await act(async () => { await vi.advanceTimersByTimeAsync(LIST_POLL_MS * 3) })
    expect(list).toHaveBeenCalledTimes(calls)
  })

  it('does not poll a list in which nothing is being analysed', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const list = vi.spyOn(candidateApi, 'list').mockResolvedValue(page([row({})]))
    renderWithProviders(<CandidateListPage />)
    await screen.findByText('82')
    const calls = list.mock.calls.length
    await act(async () => { await vi.advanceTimersByTimeAsync(LIST_POLL_MS * 3) })
    expect(list).toHaveBeenCalledTimes(calls)
  })
})
