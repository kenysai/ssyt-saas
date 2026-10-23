import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { recruitReportApi } from '../api'
import { apiError, daily, ok, type Spy } from '../testData'
import { todayBeijing } from '../utils'
import { DailyTab } from './DailyTab'

let spy: Spy
beforeEach(() => { spy = vi.spyOn(recruitReportApi, 'daily').mockResolvedValue(ok(daily())) })
afterEach(() => vi.restoreAllMocks())

describe('DailyTab', () => {
  it('asks for today in Beijing and shows the day\'s figures', async () => {
    renderWithProviders(<DailyTab />)
    const card = await screen.findByTestId('kpi-new-resumes')
    expect(spy).toHaveBeenCalledWith(todayBeijing(), false)
    expect(within(card).getByText('6')).toBeInTheDocument()
    expect(within(card).getByText('其中入储备库 2')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-pending')).getByText('2')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-held')).getByText('3')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-passfail')).getByText('1 / 1')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-noshow')).getByText('1')).toBeInTheDocument()
  })

  it('lists the new resumes, the interviews waiting and the no-shows, with their phone, job, round and the time in Beijing', async () => {
    renderWithProviders(<DailyTab />)
    const resumes = await screen.findByTestId('list-new-resumes')
    expect(within(resumes).getByText('张三')).toBeInTheDocument()
    expect(within(resumes).getByText('13800000001')).toBeInTheDocument()
    expect(within(resumes).getByText('Java 工程师')).toBeInTheDocument()
    expect(within(resumes).getByText('AI 82')).toBeInTheDocument()
    const pending = screen.getByTestId('list-pending')
    expect(within(pending).getByText('第 2 轮 · 王面')).toBeInTheDocument()
    expect(within(pending).getByText('14:30')).toBeInTheDocument() // 06:30 UTC
    const noShow = screen.getByTestId('list-no-show')
    expect(within(noShow).getByText('王五')).toBeInTheDocument()
    expect(within(noShow).getByText('第 1 轮 · 赵面')).toBeInTheDocument()
  })

  it('shows no AI score for a resume that has not been scored (the server sends 0)', async () => {
    spy.mockResolvedValue(ok(daily({ new_resume_candidates: [{ candidate_id: 11, name: '张三', phone: '13800000001', job_title: 'Java 工程师', ai_score: 0 }] })))
    renderWithProviders(<DailyTab />)
    const resumes = await screen.findByTestId('list-new-resumes')
    expect(within(resumes).getByText('张三')).toBeInTheDocument()
    expect(within(resumes).queryByText(/^AI \d/)).not.toBeInTheDocument()
  })

  it('says a list is empty in its own words, and that a long one was cut', async () => {
    spy.mockResolvedValue(ok(daily({ pending_candidates: [], no_show_candidates: [], new_resume_candidates_truncated: true })))
    renderWithProviders(<DailyTab />)
    const pending = await screen.findByTestId('list-pending')
    expect(pending).toHaveTextContent('当天无待面试')
    expect(within(screen.getByTestId('list-new-resumes')).getByText('名单只显示前 200 条。')).toBeInTheDocument()
    expect(within(pending).queryByText('名单只显示前 200 条。')).not.toBeInTheDocument()
  })

  it('opens a person\'s record from the name when allowed, and shows plain names when not', async () => {
    const onOpenCandidate = vi.fn()
    const first = renderWithProviders(<DailyTab onOpenCandidate={onOpenCandidate} />)
    await userEvent.click(await screen.findByRole('button', { name: '李四' }))
    expect(onOpenCandidate).toHaveBeenCalledWith(12)
    first.unmount()
    renderWithProviders(<DailyTab />)
    expect(await screen.findByText('李四')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '李四' })).not.toBeInTheDocument()
  })

  it('asks for another day, and for today again with the button', async () => {
    renderWithProviders(<DailyTab />)
    await screen.findByTestId('kpi-new-resumes')
    fireEvent.change(screen.getByLabelText('日期'), { target: { value: '2026-05-20' } })
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith('2026-05-20', false))
    await userEvent.click(screen.getByRole('button', { name: '今天' }))
    await waitFor(() => expect(spy).toHaveBeenLastCalledWith(todayBeijing(), false))
  })

  it('does not ask for a day that is not a day (a half typed date, 30 February)', async () => {
    renderWithProviders(<DailyTab />)
    await screen.findByTestId('kpi-new-resumes')
    const calls = spy.mock.calls.length
    fireEvent.change(screen.getByLabelText('日期'), { target: { value: '2026-02-30' } })
    fireEvent.change(screen.getByLabelText('日期'), { target: { value: '' } })
    expect(spy.mock.calls.length).toBe(calls)
  })

  it('says the load failed, with a retry', async () => {
    spy.mockRejectedValueOnce(apiError(500, 'INTERNAL_ERROR'))
    renderWithProviders(<DailyTab />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByTestId('kpi-new-resumes')).toBeInTheDocument()
  })

  it('exports the day that is shown', async () => {
    const exp = vi.spyOn(recruitReportApi, 'export').mockResolvedValue(new Blob(['x']))
    Object.assign(window.URL, { createObjectURL: vi.fn(() => 'blob:x'), revokeObjectURL: vi.fn() })
    renderWithProviders(<DailyTab />)
    await screen.findByTestId('kpi-new-resumes')
    fireEvent.change(screen.getByLabelText('日期'), { target: { value: '2026-05-20' } })
    await userEvent.click(screen.getByRole('button', { name: '导出' }))
    await waitFor(() => expect(exp).toHaveBeenCalledWith('daily', 'xlsx', { day: '2026-05-20' }))
  })
})
