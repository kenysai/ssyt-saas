import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { settlementApi, type SettlementMonth, type SettlementAnomaly, type SettlementLine } from '../api'
import { SettlementPage } from './SettlementPage'

const bu = (id: number, name: string) => ({ id, name })

const line = (over: Partial<SettlementLine> = {}) =>
  ({
    id: 1,
    kind: 'regular',
    employee_id: 7,
    employee_name: '张三',
    employee_no: 'SS00007',
    project_id: 3,
    project_name: '示例项目',
    supply_bu: bu(10, '研发 BU'),
    demand_bu: bu(20, '交付 BU'),
    base_level: 'senior',
    manmonths: 1,
    rate: 60000,
    amount: 60000,
    created_at: '2026-09-30T10:00:00Z',
    ...over,
  }) as SettlementLine

const anomaly = (over: Partial<SettlementAnomaly> = {}) =>
  ({
    month: '2026-09',
    employee_id: 7,
    employee_name: '李四',
    employee_no: 'SS00008',
    project_id: 3,
    project_name: '示例项目',
    department_id: 0,
    department_name: '',
    supply_bu_id: 0,
    reason: 'no_department',
    manmonths: 0.5,
    ...over,
  }) as SettlementAnomaly

const month = (over: Partial<SettlementMonth> = {}) =>
  ({
    month: '2026-09',
    status: 'draft',
    can_close: true,
    total: 60000,
    lines: [line()],
    anomalies: [],
    ...over,
  }) as SettlementMonth

const ok = <T,>(data: T) => ({ success: true as const, data })

const show = (view: SettlementMonth) => {
  vi.spyOn(settlementApi, 'month').mockResolvedValue(ok(view))
}

beforeEach(() => {
  useAuthStore.setState({ permissions: ['settlement:view', 'settlement:manage'], user: null })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

describe('SettlementPage', () => {
  it('prices the month per pair of BUs and lists the line behind it', async () => {
    show(month())
    renderWithProviders(<SettlementPage />)

    // the same amount appears in the matrix and in the detail row
    const amounts = await screen.findAllByText('60,000.00')
    expect(amounts.length).toBeGreaterThanOrEqual(2)
    expect(screen.getAllByText('研发 BU').length).toBeGreaterThanOrEqual(2)
    expect(screen.getAllByText('交付 BU').length).toBeGreaterThanOrEqual(2)
    expect(screen.getByRole('row', { name: /张三/ })).toHaveTextContent('示例项目')
    expect(screen.getByTestId('settlement-matrix-total')).toHaveTextContent('60,000.00')
    expect(screen.getByTestId('settlement-status')).toHaveTextContent('草稿')
  })

  it('groups the adjustments of earlier months apart from the month itself', async () => {
    show(
      month({
        total: 55000,
        lines: [
          line(),
          line({ id: 2, kind: 'adjustment', adjusts_month: '2026-08', manmonths: -0.083, amount: -5000 }),
        ],
      }),
    )
    renderWithProviders(<SettlementPage />)

    expect(await screen.findByText('调整明细')).toBeInTheDocument()
    const row = screen.getByRole('row', { name: /2026-08/ })
    expect(row).toHaveTextContent('-5,000.00')
    expect(row).toHaveTextContent('-0.083')
    // the stat line, the matrix total and the two line amounts
    expect(screen.getAllByText('55,000.00').length).toBeGreaterThanOrEqual(2)
  })

  it('lists what stops the close and sends the reader to where the fix is', async () => {
    show(month({ can_close: false, blocked_reason: 'anomalies', anomalies: [anomaly()] }))
    renderWithProviders(<SettlementPage />)

    expect(await screen.findByTestId('settlement-blocked-anomalies')).toHaveTextContent('有 1 条异常')
    const row = screen.getByRole('row', { name: /李四/ })
    expect(within(row).getByText('当月没有部门')).toBeInTheDocument()
    expect(within(row).getByRole('button', { name: '去处理' })).toBeInTheDocument()
    expect(screen.getByTestId('settlement-close')).toBeDisabled()
  })

  it('says a month older than settlement itself is not settled, and offers no close', async () => {
    show(month({ can_close: false, blocked_reason: 'before_launch' }))
    renderWithProviders(<SettlementPage />)

    expect(await screen.findByTestId('settlement-blocked-launch')).toHaveTextContent('这个月早于内部结算开始月份')
    expect(screen.getByTestId('settlement-close')).toBeDisabled()
  })

  it('says the month is blocked when the things to fix are outside what the reader may see', async () => {
    // a BU leader is told the month cannot close, not how many anomalies the other BUs have
    show(month({ can_close: false, blocked_reason: 'anomalies', anomalies: [] }))
    renderWithProviders(<SettlementPage />)

    expect(await screen.findByTestId('settlement-blocked-anomalies')).toHaveTextContent('本月有异常，处理完才能关账')
    expect(screen.queryByText('异常', { selector: 'th' })).not.toBeInTheDocument()
  })

  it('has no fix link for a missing price: that one is fixed in the settings', async () => {
    show(month({ can_close: false, blocked_reason: 'anomalies', anomalies: [anomaly({ reason: 'no_rate' })] }))
    renderWithProviders(<SettlementPage />)

    const row = await screen.findByRole('row', { name: /李四/ })
    expect(within(row).getByText('该职级当月没有单价')).toBeInTheDocument()
    expect(within(row).getByText('系统设置 → 职级单价')).toBeInTheDocument()
    expect(within(row).queryByRole('button')).not.toBeInTheDocument()
  })

  it('asks first, then closes the month and shows who closed it', async () => {
    const closed = month({
      status: 'closed',
      can_close: false,
      closed_by: 'u-fin',
      closed_by_name: '财务小张',
      closed_at: '2026-10-01T02:00:00Z',
    })
    // the first read is the draft, every read after the close is the frozen month
    vi.spyOn(settlementApi, 'month').mockResolvedValueOnce(ok(month())).mockResolvedValue(ok(closed))
    const close = vi.spyOn(settlementApi, 'closeMonth').mockResolvedValue(ok(closed))
    renderWithProviders(<SettlementPage />)

    await userEvent.click(await screen.findByTestId('settlement-close'))
    expect(await screen.findByText(/关账后本月明细定稿/)).toBeInTheDocument()
    // antd leaves the page behind the modal in the a11y tree (MUI hid it with aria-hidden),
    // so the page's own "关账" button is still reachable: pick the one inside the dialog.
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '关账' }))

    expect(close).toHaveBeenCalledTimes(1)
    // the page comes back closed: the button is gone for good and the month says who froze it
    await waitFor(() => expect(screen.getByTestId('settlement-status')).toHaveTextContent('已关账'))
    expect(screen.getByTestId('settlement-closed-by')).toHaveTextContent('财务小张')
    expect(screen.getByTestId('settlement-close')).toBeDisabled()
  })

  it('exports the month as the file the reader picked', async () => {
    show(month())
    const exported = vi.spyOn(settlementApi, 'exportMonth').mockResolvedValue(undefined)
    renderWithProviders(<SettlementPage />)

    await userEvent.click(await screen.findByTestId('settlement-export'))
    // Excel is the default the finance team opens
    expect(exported).toHaveBeenLastCalledWith(expect.any(String), 'xlsx')

    // antd's select: the item that takes the click carries its text as a title
    await userEvent.click(screen.getByRole('combobox'))
    await userEvent.click(await screen.findByTitle('CSV'))
    await userEvent.click(screen.getByTestId('settlement-export'))
    expect(exported).toHaveBeenLastCalledWith(expect.any(String), 'csv')
  })

  it('keeps the button from a reader who may look but not close', async () => {
    useAuthStore.setState({ permissions: ['settlement:view'], user: null })
    show(month())
    renderWithProviders(<SettlementPage />)

    await screen.findByTestId('settlement-status')
    expect(screen.getByTestId('settlement-close')).toBeDisabled()
  })
})

it('requires a reason before recording historical ownership correction', async () => {
 show(month({ status: 'closed', can_close: false }))
 const correct = vi.spyOn(settlementApi, 'correctContext').mockResolvedValue(undefined)
 renderWithProviders(<SettlementPage />)
 await userEvent.click(await screen.findByRole('button', { name: '历史归属纠错' }))
 const dialog = screen.getByRole('dialog')
 const submit = within(dialog).getByRole('button', { name: '提交归属纠错' })
 expect(submit).toBeDisabled()
 await userEvent.type(within(dialog).getByLabelText('纠错原因'), '原项目归属录入错误')
 await userEvent.click(submit)
 await waitFor(() => expect(correct).toHaveBeenCalledWith(expect.stringMatching(/^\d{4}-\d{2}$/), '原项目归属录入错误'))
 await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
})
