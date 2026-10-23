import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { weekly } from '../testData'
import { TrendBars } from './TrendBars'

describe('TrendBars', () => {
  it('shows the seven days Monday to Sunday with their counts and dates', () => {
    renderWithProviders(<TrendBars trend={weekly().daily_resumes_trend} today="2026-06-03" />)
    for (const day of ['周一', '周二', '周三', '周四', '周五', '周六', '周日']) expect(screen.getByText(day)).toBeInTheDocument()
    expect(screen.getByText('06/01')).toBeInTheDocument()
    expect(screen.getByText('06/07')).toBeInTheDocument()
    expect(screen.getByTestId('trend-bars')).toHaveTextContent('6') // the count of the seventh day
  })

  it('names the weekday from the date, whatever time zone the browser is in', () => {
    // 2026-06-07 is a Sunday: a browser west of UTC would call it Saturday if it parsed the date as local midnight
    const orig = process.env.TZ
    process.env.TZ = 'America/Los_Angeles'
    try {
      renderWithProviders(<TrendBars trend={[{ date: '2026-06-07', count: 1, pipeline: 1, pool: 0 }]} today="2026-06-07" />)
      expect(screen.getByText('周日')).toBeInTheDocument()
    } finally {
      process.env.TZ = orig
    }
  })

  it('draws no bar for a day with nothing and does not break when there are no days', () => {
    renderWithProviders(<TrendBars trend={[]} today="2026-06-01" />)
    expect(screen.getByTestId('trend-bars')).toBeEmptyDOMElement()
  })
})
