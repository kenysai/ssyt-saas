import { describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { version } from '../testData'
import { InsightHistoryDialog } from './InsightHistoryDialog'

type Props = Parameters<typeof InsightHistoryDialog>[0]
const base = (over: Partial<Props> = {}): Props => ({
  period: 'weekly', start: '2026-06-01', end: '2026-06-07', history: { isLoading: false, isError: false, refetch: vi.fn() as never }, items: [], onClose: vi.fn(), ...over,
})

describe('InsightHistoryDialog', () => {
  it('shows a spinner while the versions are loading', () => {
    renderWithProviders(<InsightHistoryDialog {...base({ history: { isLoading: true, isError: false, refetch: vi.fn() as never } })} />)
    expect(screen.getByRole('progressbar')).toBeInTheDocument()
  })

  it('says the load failed and tries again on request', async () => {
    const refetch = vi.fn()
    renderWithProviders(<InsightHistoryDialog {...base({ history: { isLoading: false, isError: true, refetch: refetch as never } })} />)
    expect(screen.getByText('无法获取历史版本，请稍后重试')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(refetch).toHaveBeenCalled()
  })

  it('says there is nothing yet for the period', () => {
    renderWithProviders(<InsightHistoryDialog {...base()} />)
    expect(screen.getByText('当前周期尚未生成历史记录')).toBeInTheDocument()
  })

  it('lists the versions with the current one marked, who made each, with what, and where it came from', () => {
    const items = [
      version(3, { is_current: true, source: 'ai', model_name: 'big-model', generated_by: '管理员' }),
      version(2, { source: 'local_fallback', used_ai: false, model_name: null, generated_by: null }),
    ]
    renderWithProviders(<InsightHistoryDialog {...base({ items })} />)
    const v3 = screen.getByRole('button', { name: '版本 3' })
    expect(within(v3).getByText('当前')).toBeInTheDocument()
    expect(within(v3).getByText('AI 生成')).toBeInTheDocument()
    expect(within(v3).getByText('big-model')).toBeInTheDocument()
    expect(within(v3).getByText('管理员')).toBeInTheDocument()
    const v2 = screen.getByRole('button', { name: '版本 2' })
    expect(within(v2).queryByText('当前')).not.toBeInTheDocument()
    expect(within(v2).getByText('本地摘要')).toBeInTheDocument()
    expect(within(v2).getByText('系统')).toBeInTheDocument() // no user: the system made it
  })

  it('opens one version: its text, and the numbers that could not be checked, and goes back to the list', async () => {
    const items = [version(2, { summary: '第二版的正文', numbers_unverified: ['77'] }), version(1)]
    renderWithProviders(<InsightHistoryDialog {...base({ items })} />)
    await userEvent.click(screen.getByRole('button', { name: '版本 2' }))
    expect(screen.getByText('版本 2 详情')).toBeInTheDocument()
    expect(screen.getByText('第二版的正文')).toBeInTheDocument()
    expect(screen.getByText(/没能在报表数据里核对到：77/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '返回列表' }))
    expect(screen.getByRole('button', { name: '版本 1' })).toBeInTheDocument()
  })

  it('closes from the cross and from the button', async () => {
    const onClose = vi.fn()
    renderWithProviders(<InsightHistoryDialog {...base({ onClose })} />)
    const buttons = screen.getAllByRole('button', { name: '关闭' })
    for (const b of buttons) await userEvent.click(b)
    expect(onClose).toHaveBeenCalledTimes(buttons.length)
    expect(buttons.length).toBe(2)
  })
})
