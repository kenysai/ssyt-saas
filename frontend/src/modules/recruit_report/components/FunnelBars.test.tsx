import { describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import type { FunnelStage } from '../api'
import { FunnelBars } from './FunnelBars'

const funnel = (counts: [number, number, number, number]): FunnelStage[] => {
  const stages = ['intake', 'interview', 'offer', 'onboarded'] as const
  return stages.map((stage, i) => {
    const lost = i === 0 ? 0 : Math.max(counts[i - 1] - counts[i], 0)
    return {
      stage,
      count: counts[i],
      rate_pct: counts[0] ? Math.round((counts[i] * 1000) / counts[0]) / 10 : 0,
      lost,
      lost_pct: i === 0 || !counts[i - 1] ? 0 : Math.round((lost * 1000) / counts[i - 1]) / 10,
    }
  })
}

describe('FunnelBars', () => {
  it('shows the four levels with their people and their share of the intake', () => {
    renderWithProviders(<FunnelBars funnel={funnel([120, 70, 25, 15])} />)
    expect(screen.getByText('简历入库')).toBeInTheDocument()
    expect(screen.getByText('进入面试')).toBeInTheDocument()
    expect(screen.getByText('待录用')).toBeInTheDocument()
    expect(screen.getByText('成功入职')).toBeInTheDocument()
    expect(screen.getByText('120 人 · 占入库 100.0%')).toBeInTheDocument()
    expect(screen.getByText('70 人 · 占入库 58.3%')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: '待录用 25' })).toBeInTheDocument()
  })

  it('says how many reached each level after the first and how many were lost on the way, in the original words', () => {
    renderWithProviders(<FunnelBars funnel={funnel([120, 70, 25, 15])} />)
    expect(screen.getByText('✓ 70 人走到这一步')).toBeInTheDocument()
    expect(screen.getByText('✗ 50 人未进入面试（41.7%）')).toBeInTheDocument()
    expect(screen.getByText('✗ 45 人面试后未到录用（64.3%）')).toBeInTheDocument()
    expect(screen.getByText('✗ 10 人录用后未入职（40.0%）')).toBeInTheDocument()
  })

  it('says there was no loss at a level where nobody was lost, instead of a loss of 0', () => {
    renderWithProviders(<FunnelBars funnel={funnel([10, 10, 5, 5])} />)
    expect(screen.getByText('本环节无流失')).toBeInTheDocument()
    expect(screen.queryByText(/✗ 0 人/)).not.toBeInTheDocument()
  })

  it('does not show four empty bars when nobody is in the funnel', () => {
    renderWithProviders(<FunnelBars funnel={funnel([0, 0, 0, 0])} />)
    expect(screen.getByText('暂无数据')).toBeInTheDocument()
    expect(screen.queryByText('简历入库')).not.toBeInTheDocument()
  })

  it('opens the list of the people who got to a level, or of those lost on the way to it', async () => {
    const onOpen = vi.fn()
    renderWithProviders(<FunnelBars funnel={funnel([120, 70, 25, 15])} onOpen={onOpen} />)
    await userEvent.click(screen.getByRole('button', { name: '查看名单' }))
    await userEvent.click(screen.getByRole('button', { name: '✓ 25 人走到这一步' }))
    await userEvent.click(screen.getByRole('button', { name: '✗ 50 人未进入面试（41.7%）' }))
    expect(onOpen.mock.calls).toEqual([['intake', false], ['offer', false], ['interview', true]])
  })

  it('shows the same figures as plain text, no buttons, for who may not open candidates', () => {
    renderWithProviders(<FunnelBars funnel={funnel([120, 70, 25, 15])} />)
    const bars = screen.getByTestId('funnel-bars')
    expect(within(bars).queryAllByRole('button')).toHaveLength(0)
    expect(within(bars).getByText('✓ 70 人走到这一步')).toBeInTheDocument()
  })

  it('keeps a bar visible for a level with a few people and none for a level with nobody', () => {
    renderWithProviders(<FunnelBars funnel={funnel([1000, 1, 0, 0])} />)
    const widthOf = (name: string) => (screen.getByRole('img', { name }) as HTMLElement).className
    expect(screen.getByRole('img', { name: '进入面试 1' })).toBeInTheDocument()
    expect(widthOf('进入面试 1')).toBeTruthy()
    expect(screen.getByRole('img', { name: '待录用 0' })).toHaveTextContent('')
  })

  it('explains what a level counts, and that the offer level includes the offers that were sent', () => {
    renderWithProviders(<FunnelBars funnel={funnel([10, 8, 4, 2])} />)
    expect(screen.getByText(/曾经走到过这一步/)).toBeInTheDocument()
    expect(screen.getByText(/已发出过 Offer 的人/)).toBeInTheDocument()
  })
})
