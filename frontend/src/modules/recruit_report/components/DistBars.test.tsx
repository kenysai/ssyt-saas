import { describe, expect, it } from 'vitest'
import { screen, within } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { DistBars } from './DistBars'

describe('DistBars', () => {
  it('shows every row with its label and count, so a row with nobody keeps its line', () => {
    renderWithProviders(<DistBars testId="d" rows={[{ key: 'a', label: '15K 以下', count: 3 }, { key: 'b', label: '15–25K', count: 0 }]} empty="暂无数据" />)
    const box = screen.getByTestId('d')
    expect(within(box).getByText('15K 以下')).toBeInTheDocument()
    expect(within(box).getByText('15–25K')).toBeInTheDocument()
    expect(within(box).getByText('3')).toBeInTheDocument()
    expect(within(box).getByText('0')).toBeInTheDocument()
  })

  it('fills the height of the card it stands in without losing a row', () => {
    renderWithProviders(<DistBars fill testId="d" rows={[{ key: 'a', label: '待审', count: 3 }, { key: 'b', label: '面试中', count: 1 }]} />)
    const box = screen.getByTestId('d')
    expect(within(box).getByText('待审')).toBeInTheDocument()
    expect(within(box).getByText('面试中')).toBeInTheDocument()
  })

  it('says there is nothing, instead of bars of nothing, when there are no rows or every count is 0', () => {
    const { rerender } = renderWithProviders(<DistBars rows={[]} empty="暂无数据" />)
    expect(screen.getByText('暂无数据')).toBeInTheDocument()
    rerender(<DistBars rows={[{ key: 'a', label: '甲', count: 0 }]} empty="这里没有数据" />)
    expect(screen.queryByText('甲')).not.toBeInTheDocument()
    expect(screen.getByText('这里没有数据')).toBeInTheDocument()
  })
})
