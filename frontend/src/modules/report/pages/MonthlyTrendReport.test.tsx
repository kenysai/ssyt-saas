import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { reportApi } from '../api'
import { MonthlyTrendReport } from './MonthlyTrendReport'

// jsdom has no layout for the charts, so what is tested here is which chart the metric is drawn in and what it is
// handed, not the drawing.
vi.mock('@/modules/report/components/charts/TrendLineChart', () => ({
  TrendLineChart: ({ data }: { data: { month: string; value: number }[] }) => (
    <div>折线图{data.map((d) => `${d.month}=${d.value}`).join(',')}</div>
  ),
}))
vi.mock('@/modules/report/components/charts/CategoryBarChart', () => ({
  CategoryBarChart: ({ data, valueLabel }: { data: { name: string; value: number }[]; valueLabel?: (value: number) => string }) => (
    <div>
      柱状图{data.map((d) => `${d.name}=${d.value}`).join(',')}
      {valueLabel ? `(${valueLabel(data[0].value)})` : ''}
    </div>
  ),
}))

const series = (metric: string, values: number[]) => ({
  metric,
  data: values.map((value, i) => ({ month: `2026-${String(i + 5).padStart(2, '0')}`, value })),
  total: values.reduce((a, b) => a + b, 0),
  average: values.reduce((a, b) => a + b, 0) / values.length,
  trend: 'up',
})

const EMPLOYEES = series('active_employees', [568, 593, 616, 639, 651])
const CANDIDATES = series('new_candidates', [0, 0, 11, 12])

// antd draws the clickable option in the popup and keeps a hidden copy in the combobox's own listbox, so the option
// is taken by the title the popup draws it with.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}

beforeEach(() => {
  vi.spyOn(reportApi, 'get').mockImplementation(((_path: string, params?: Record<string, unknown>) =>
    Promise.resolve(params?.metric === 'new_candidates' ? CANDIDATES : EMPLOYEES)) as never)
})
afterEach(() => vi.restoreAllMocks())

describe('MonthlyTrendReport', () => {
  it('draws a level that moves as people join as a line, with every month\'s reading on it', async () => {
    renderWithProviders(<MonthlyTrendReport />)
    expect(await screen.findByText('折线图2026-05=568,2026-06=593,2026-07=616,2026-08=639,2026-09=651')).toBeInTheDocument()
    expect(screen.queryByText(/^柱状图/)).toBeNull()
    expect(screen.getByText('活跃员工月度趋势')).toBeInTheDocument()
  })

  it('draws a count of what happened in a month as columns, so a month with nothing is a gap at zero', async () => {
    renderWithProviders(<MonthlyTrendReport />)
    await screen.findByText(/^折线图/)
    await userEvent.click(screen.getByRole('combobox', { name: '指标' }))
    await pickOption('新候选人')
    // the two empty months are drawn as 0, not as a climb out of nothing
    expect(await screen.findByText(/^柱状图2026-05=0,2026-06=0,2026-07=11,2026-08=12/)).toBeInTheDocument()
    expect(screen.queryByText(/^折线图/)).toBeNull()
    expect(screen.getByText('新候选人月度趋势')).toBeInTheDocument()
    // the readings are written on the columns: readable without the axis
    expect(screen.getByText(/\(0\)/)).toBeInTheDocument()
  })

  it('leaves the chart out when the range has no readings, and lets the table say so', async () => {
    vi.spyOn(reportApi, 'get').mockResolvedValue(series('active_employees', []) as never)
    renderWithProviders(<MonthlyTrendReport />)
    expect(await screen.findByText('无记录')).toBeInTheDocument()
    expect(screen.queryByText(/^折线图/)).toBeNull()
    expect(screen.queryByText(/^柱状图/)).toBeNull()
  })

  it('draws nothing when the figure never moves: the stats and the table already say it', async () => {
    vi.spyOn(reportApi, 'get').mockResolvedValue(series('active_projects', [34, 34, 34, 34]) as never)
    renderWithProviders(<MonthlyTrendReport />)
    expect(await screen.findByText('2026年5月')).toBeInTheDocument()
    expect(screen.queryByText(/^折线图/)).toBeNull()
    expect(screen.queryByText(/^柱状图/)).toBeNull()
    // the figures the chart would have repeated: one reading per month, all of them the same
    const rows = Array.from(document.querySelectorAll('tbody tr.ant-table-row'))
    expect(rows.map((row) => row.querySelectorAll('td')[1]?.textContent)).toEqual(['34', '34', '34', '34'])
  })

  it('lists the same readings under the chart', async () => {
    renderWithProviders(<MonthlyTrendReport />)
    await screen.findByText(/^折线图/)
    const rows = Array.from(document.querySelectorAll('tbody tr.ant-table-row'))
    expect(rows.map((row) => row.querySelector('td')?.textContent)).toEqual([
      '2026年5月', '2026年6月', '2026年7月', '2026年8月', '2026年9月',
    ])
  })
})
