import { describe, expect, it } from 'vitest'
import { screen, within } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import type { SettlementLine } from '../api'
import { BUMatrix } from './BUMatrix'

const bu = (id: number, name: string) => ({ id, name })

const line = (supply: [number, string], demand: [number, string], amount: number, over: Partial<SettlementLine> = {}) =>
  ({
    id: amount,
    kind: 'regular',
    employee_id: 1,
    employee_name: '张三',
    employee_no: 'SS00001',
    project_id: 1,
    project_name: '示例项目',
    supply_bu: bu(...supply),
    demand_bu: bu(...demand),
    base_level: 'senior',
    manmonths: 1,
    rate: amount,
    amount,
    created_at: '2026-09-30T10:00:00Z',
    ...over,
  }) as SettlementLine

describe('BUMatrix', () => {
  it('adds up what each lending BU owes each paying BU', () => {
    renderWithProviders(
      <BUMatrix
        lines={[
          line([1, '研发 BU'], [2, '交付 BU'], 60000),
          line([1, '研发 BU'], [2, '交付 BU'], 15000, { id: 2 }),
          line([1, '研发 BU'], [3, '产品 BU'], 20000, { id: 3 }),
        ]}
      />,
    )

    const research = screen.getByRole('row', { name: /研发 BU/ })
    // two lines of the same pair share a cell, the pair it never worked for stays empty
    expect(within(research).getByText('75,000.00')).toBeInTheDocument()
    expect(within(research).getByText('20,000.00')).toBeInTheDocument()
    // the row total is what the BU lent out to everyone
    expect(within(research).getByText('95,000.00')).toBeInTheDocument()
  })

  it('totals every column and the whole month, corrections included', () => {
    renderWithProviders(
      <BUMatrix
        lines={[
          line([1, '研发 BU'], [2, '交付 BU'], 60000),
          line([1, '研发 BU'], [2, '交付 BU'], -5000, { id: 2, kind: 'adjustment', adjusts_month: '2026-08' }),
          line([3, '产品 BU'], [2, '交付 BU'], 10000, { id: 3 }),
          line([3, '产品 BU'], [4, '市场 BU'], 5000, { id: 4 }),
        ]}
      />,
    )

    // the paying BU totals both lenders, and the matrix total is the month's money either way
    const foot = screen.getByRole('row', { name: /^合计/ })
    expect(within(foot).getByText('65,000.00')).toBeInTheDocument()
    expect(within(foot).getByText('5,000.00')).toBeInTheDocument()
    expect(screen.getByTestId('settlement-matrix-total')).toHaveTextContent('70,000.00')
  })

  it('marks the cells of a pair that did not happen instead of writing zeros', () => {
    renderWithProviders(<BUMatrix lines={[line([1, '研发 BU'], [2, '交付 BU'], 60000), line([3, '产品 BU'], [2, '交付 BU'], 0, { id: 2 })]} />)

    const product = screen.getByRole('row', { name: /产品 BU/ })
    expect(within(product).getAllByText('-')).toHaveLength(1)
  })

  it('says so when the month has nothing to settle', () => {
    renderWithProviders(<BUMatrix lines={[]} />)
    expect(screen.getByText('本月没有跨 BU 的投入')).toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
  })
})
