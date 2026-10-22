import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { MandatoryBadge } from './MandatoryBadge'

const items = [
  { requirement: '本科及以上', met: true, evidence: '2015 年本科毕业' },
  { requirement: '5 年 Go 经验', met: false, evidence: '只有 2 年' },
]

describe('MandatoryBadge', () => {
  it('shows nothing when the job named no must-have condition', () => {
    const { container } = renderWithProviders(<MandatoryBadge mandatory={{ passed: true, items: [], summary: '' }} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('shows a failed verdict and, on hover, every condition with its evidence and the advice', async () => {
    renderWithProviders(<MandatoryBadge mandatory={{ passed: false, items, summary: '经验不足' }} />)
    const badge = screen.getByText('必备条件 ✗')
    await userEvent.hover(badge)
    expect(await screen.findByText('5 年 Go 经验')).toBeInTheDocument()
    expect(screen.getByText('证据：只有 2 年')).toBeInTheDocument()
    expect(screen.getByText('经验不足')).toBeInTheDocument()
    expect(screen.getByText('以上条件未满足，仅供参考，HR 可自行决定是否安排面试。')).toBeInTheDocument()
  })

  it('shows a passed verdict without the advice', async () => {
    renderWithProviders(<MandatoryBadge mandatory={{ passed: true, items: [items[0]], summary: '' }} />)
    await userEvent.hover(screen.getByText('必备条件 ✓'))
    expect(await screen.findByText('本科及以上')).toBeInTheDocument()
    expect(screen.getByText('全部满足')).toBeInTheDocument()
    expect(screen.queryByText(/仅供参考/)).not.toBeInTheDocument()
  })
})
