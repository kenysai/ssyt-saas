import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { recruitReportApi, type FunnelCandidate } from '../api'
import { apiError, ok } from '../testData'
import { FunnelCandidatesDialog } from './FunnelCandidatesDialog'

const person = (id: number, name: string): FunnelCandidate => ({ candidate_id: id, name, phone: `1380000000${id}`, current_status: '面试中', job_title: 'Java 工程师', base_city: '杭州' })
// somebody who picked 浙江 / 杭州 from the dictionary: the code is what the row carries, the text column is empty
const coded = (id: number, name: string): FunnelCandidate => ({ candidate_id: id, name, phone: `1380000000${id}`, current_status: '面试中', job_title: 'Java 工程师', base_city: '', district_name: '浙江 / 杭州' })
const page = (items: FunnelCandidate[], total = items.length, pageNo = 1) => ok({ items, total, page: pageNo, page_size: 20 })

afterEach(() => vi.restoreAllMocks())

describe('FunnelCandidatesDialog', () => {
  it('asks for the people who got to the level, in the window of the funnel, and lists them', async () => {
    const spy = vi.spyOn(recruitReportApi, 'funnelCandidates').mockResolvedValue(page([person(1, '张三'), person(2, '李四')]))
    renderWithProviders(<FunnelCandidatesDialog stage="offer" loss={false} range={{ date_from: '2026-06-01', date_to: '2026-06-07' }} onClose={vi.fn()} />)
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.getByText('李四')).toBeInTheDocument()
    expect(spy).toHaveBeenCalledWith({ stage: 'offer', loss: false, date_from: '2026-06-01', date_to: '2026-06-07', page: 1, page_size: 20 })
    expect(screen.getByText('待录用 · 走到这一步的人')).toBeInTheDocument()
    expect(screen.getAllByText('面试中').length).toBeGreaterThan(0) // the status, in words
    expect(screen.getAllByText('杭州')).toHaveLength(2)
  })

  it('shows the dictionary name of the Base地 when the server sends one, and the typed city when it does not', async () => {
    vi.spyOn(recruitReportApi, 'funnelCandidates').mockResolvedValue(page([coded(1, '张三'), person(2, '李四')]))
    renderWithProviders(<FunnelCandidatesDialog stage="offer" loss={false} range={{}} onClose={vi.fn()} />)
    expect(await screen.findByText('浙江 / 杭州')).toBeInTheDocument()
    expect(screen.getAllByText('浙江 / 杭州')).toHaveLength(1)
    expect(screen.getByText('杭州')).toBeInTheDocument()
  })

  it('asks for the people lost on the way to the level when it is the loss that was clicked', async () => {
    const spy = vi.spyOn(recruitReportApi, 'funnelCandidates').mockResolvedValue(page([person(3, '王五')]))
    renderWithProviders(<FunnelCandidatesDialog stage="interview" loss range={{}} onClose={vi.fn()} />)
    expect(await screen.findByText('王五')).toBeInTheDocument()
    expect(spy).toHaveBeenCalledWith({ stage: 'interview', loss: true, page: 1, page_size: 20 })
    expect(screen.getByText('未进入面试的人')).toBeInTheDocument()
  })

  it('opens a person\'s record from the name, only when it is allowed to', async () => {
    vi.spyOn(recruitReportApi, 'funnelCandidates').mockResolvedValue(page([person(1, '张三')]))
    const onOpen = vi.fn()
    const first = renderWithProviders(<FunnelCandidatesDialog stage="intake" loss={false} range={{}} onOpenCandidate={onOpen} onClose={vi.fn()} />)
    await userEvent.click(await screen.findByRole('button', { name: '张三' }))
    expect(onOpen).toHaveBeenCalledWith(1)
    first.unmount()
    renderWithProviders(<FunnelCandidatesDialog stage="intake" loss={false} range={{}} onClose={vi.fn()} />)
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '张三' })).not.toBeInTheDocument()
  })

  it('asks for the next page of a long list, a page of 20 at a time', async () => {
    const spy = vi.spyOn(recruitReportApi, 'funnelCandidates').mockImplementation(async (p) =>
      page(p.page === 1 ? [person(1, '第一页的人')] : [person(21, '第二页的人')], 45, p.page))
    renderWithProviders(<FunnelCandidatesDialog stage="intake" loss={false} range={{}} onClose={vi.fn()} />)
    expect(await screen.findByText('第一页的人')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: /next page|下一页/i }))
    expect(await screen.findByText('第二页的人')).toBeInTheDocument()
    expect(spy).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2, page_size: 20 }))
  })

  it('says the list could not be loaded, with a retry, instead of an empty list', async () => {
    const spy = vi.spyOn(recruitReportApi, 'funnelCandidates').mockRejectedValueOnce(apiError(500, 'INTERNAL_ERROR')).mockResolvedValue(page([person(1, '张三')]))
    renderWithProviders(<FunnelCandidatesDialog stage="intake" loss={false} range={{}} onClose={vi.fn()} />)
    expect(await screen.findByText(/加载失败/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(spy).toHaveBeenCalledTimes(2)
  })

  it('says nobody is on the list when nobody is', async () => {
    vi.spyOn(recruitReportApi, 'funnelCandidates').mockResolvedValue(page([]))
    renderWithProviders(<FunnelCandidatesDialog stage="offer" loss range={{}} onClose={vi.fn()} />)
    await waitFor(() => expect(screen.getByText('暂无数据')).toBeInTheDocument())
  })

  it('closes', async () => {
    vi.spyOn(recruitReportApi, 'funnelCandidates').mockResolvedValue(page([]))
    const onClose = vi.fn()
    renderWithProviders(<FunnelCandidatesDialog stage="offer" loss range={{}} onClose={onClose} />)
    await userEvent.click(screen.getAllByRole('button', { name: '关闭' })[0])
    expect(onClose).toHaveBeenCalled()
  })
})
