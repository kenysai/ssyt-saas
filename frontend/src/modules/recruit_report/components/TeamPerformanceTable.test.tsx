import { describe, expect, it } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { fmtPct } from '../utils'
import type { TeamPerf } from '../api'
import { TeamPerformanceTable } from './TeamPerformanceTable'

const row = (name: string, total: number, onboarded: number, rate: number | null = total ? (onboarded * 100) / total : null): TeamPerf => ({
  project_team_id: Math.floor(Math.random() * 10000),
  project_team: name,
  total,
  onboarded,
  rate_pct: rate ?? 0,
  avg_cycle_days: total ? 14.5 : 0,
})

describe('TeamPerformanceTable', () => {
  it('shows every project team ranked by index with how many were onboarded and what the rate is', () => {
    const teams = [row('平台组', 30, 12), row('产品组', 20, 10), row('AI 团队', 10, 3)]
    renderWithProviders(<TeamPerformanceTable rows={teams} hint="口径说明" />)
    expect(screen.getByText('平台组')).toBeInTheDocument()
    expect(screen.getByText('30')).toBeInTheDocument()
    expect(screen.getByText('12')).toBeInTheDocument()
    expect(screen.getByText('40.0%')).toBeInTheDocument()
    // the rank is the place in the list the server sent (best first)
    const rows = screen.getAllByRole('row').filter((r) => r.getAttribute('data-rowindex') !== null)
    expect(rows.map((r) => r.querySelector('[data-field="rank"]')?.textContent)).toEqual(['1', '2', '3'])
    expect(screen.getAllByText('14.5 天')).toHaveLength(3)
  })

  it('shows a dash for the rate and the cycle when nobody was entered, since there is no conversion', () => {
    const teams = [row('空组', 0, 0)]
    renderWithProviders(<TeamPerformanceTable rows={teams} hint="口径说明" />)
    expect(screen.getByText('空组')).toBeInTheDocument()
    expect(screen.getAllByText('—')).toHaveLength(2) // the rate and the cycle
  })

  it('lists every project team, with no paging, however many there are', () => {
    const teams = Array.from({ length: 12 }, (_, i) => row(`组${i + 1}`, 5, 1))
    renderWithProviders(<TeamPerformanceTable rows={teams} hint="口径说明" />)
    expect(screen.getByText('组1')).toBeInTheDocument()
    expect(screen.getByText('组12')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /下一页|Next page/ })).not.toBeInTheDocument()
  })

  it('says there are no figures when the table is empty', () => {
    renderWithProviders(<TeamPerformanceTable rows={[]} hint="" />)
    expect(screen.getByText('暂无数据')).toBeInTheDocument()
  })
})

describe('rate formats', () => {
  it('shows a rate with one decimal and a dash when there is no denominator', () => {
    expect(fmtPct(40)).toBe('40.0%')
    expect(fmtPct(33.3)).toBe('33.3%')
    expect(fmtPct(0)).toBe('0.0%')
    expect(fmtPct(null)).toBe('—')
    expect(fmtPct(undefined)).toBe('—')
  })
})
