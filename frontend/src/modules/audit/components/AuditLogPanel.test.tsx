import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { auditApi, type AuditEvent, type AuditEventPage, type AuditStatus } from '../api'
import { formatAuditTime } from '../utils'
import { AuditLogPanel } from './AuditLogPanel'

const ok = <T,>(data: T) => ({ success: true as const, data })
const httpError = (status: number, message = 'server words') => Promise.reject({ response: { status, data: { error: { message } } } })

const ev = (id: number, extra: Partial<AuditEvent> = {}): AuditEvent => ({
  id, occurred_at: '2026-10-16T08:30:15Z', category: 'security', action: 'update', outcome: 'success',
  user_id: 'u1', user_name: '张三', ip: '10.0.0.5', method: 'PUT', route: '/api/roles/:id/permissions', path: '/api/roles/5/permissions',
  query: '', resource: 'roles', resource_id: '5', status: 200, duration_ms: 18, repeat_count: 1, summary: null, request_id: 'req-abc', ...extra,
})
const pageOf = (items: AuditEvent[], extra: Partial<AuditEventPage> = {}): AuditEventPage => ({ items, has_more: false, ...extra })
const STATUS: AuditStatus = {
  enabled: true, log_reads: true, retention_days: 365, queue_depth: 0, oldest_event_at: '2026-01-02T03:04:05Z',
  counters: { enqueued: 10, written: 10, dropped_read: 0, failed_batches: 0, spilled_to_log: 0, queue_depth: 0 },
}

// jsdom has no layout; give the grid a size so it renders its rows.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1400)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1400)
})
afterEach(() => vi.restoreAllMocks())

function show(page: AuditEventPage = pageOf([ev(1)]), status: AuditStatus | null = STATUS) {
  const list = vi.spyOn(auditApi, 'list').mockResolvedValue(ok(page))
  vi.spyOn(auditApi, 'status').mockImplementation(() => (status ? Promise.resolve(ok(status)) : httpError(500)))
  renderWithProviders(<AuditLogPanel />)
  return list
}
const lastParams = (list: ReturnType<typeof show>) => list.mock.calls[list.mock.calls.length - 1][0]
// antd's select keeps the chosen text in the panel around the combobox input (whose own value is always empty), and
// clicking the `role="option"` copy does nothing: the option to click is the visible one.
const choose = async (label: string, option: string) => {
  await userEvent.click(screen.getByRole('combobox', { name: label }))
  await userEvent.click(await screen.findByText(option, { selector: '.ant-select-item-option-content' }))
}
const rowOf = async (text: string) => (await screen.findByText(text)).closest('tr') as HTMLElement

describe('AuditLogPanel rows', () => {
  it('shows an event in words: time, who, what, to what, result, address, duration', async () => {
    show()
    const row = await rowOf('张三')
    expect(within(row).getByText(formatAuditTime('2026-10-16T08:30:15Z'))).toBeInTheDocument()
    expect(within(row).getByText('修改')).toBeInTheDocument()
    expect(within(row).getByText('角色 #5')).toBeInTheDocument()
    expect(within(row).getByText('成功')).toBeInTheDocument()
    expect(within(row).getByText('10.0.0.5')).toBeInTheDocument()
    expect(within(row).getByText('18 ms')).toBeInTheDocument()
  })

  it('says anonymous when there is no user, and shows a refusal and a failed sign-in as such', async () => {
    show(pageOf([
      ev(1, { user_id: null, user_name: null, ip: null, category: 'auth', action: 'login_failed', outcome: 'failure', resource: 'auth', resource_id: null, status: 401 }),
      ev(2, { category: 'read', action: 'list', outcome: 'denied', resource: 'employees', resource_id: null, status: 403, user_name: null, user_id: 'u9' }),
    ]))
    const failed = await rowOf('登录失败')
    expect(within(failed).getByText('匿名')).toBeInTheDocument()
    expect(within(failed).getByText('失败')).toBeInTheDocument()
    const denied = await rowOf('被拒绝')
    expect(within(denied).getByText('u9')).toBeInTheDocument() // no name: the account id
    expect(within(denied).getByText('查看列表')).toBeInTheDocument()
    expect(within(denied).getByText('员工')).toBeInTheDocument()
  })

  it('shows how many identical views were merged into a row', async () => {
    show(pageOf([ev(1, { category: 'read', action: 'list', resource: 'employees', resource_id: null, repeat_count: 7 })]))
    expect(await screen.findByText('×7')).toBeInTheDocument()
    expect(screen.getByTitle('7 次相同的查看已合并')).toBeInTheDocument()
  })

  it('shows the raw value for an action or a resource that has no wording yet', async () => {
    show(pageOf([ev(1, { action: 'brand_new_action', resource: 'wecom/sync/pending', resource_id: null }), ev(2, { resource: 'candidates/trash', resource_id: null, user_name: '李四' }), ev(3, { resource: 'new-thing/x', resource_id: null, user_name: '王五' })]))
    expect(await screen.findByText('brand_new_action')).toBeInTheDocument()
    expect(screen.getByText('企业微信 / sync/pending')).toBeInTheDocument()
    expect(screen.getByText('候选人回收站')).toBeInTheDocument()
    expect(screen.getByText('new-thing/x')).toBeInTheDocument()
  })

  it('says so when nothing matches', async () => {
    show(pageOf([]))
    expect(await screen.findByText('这个范围内没有符合条件的记录')).toBeInTheDocument()
  })

  it('shows a loading state until the first page arrives', async () => {
    vi.spyOn(auditApi, 'list').mockReturnValue(new Promise(() => undefined))
    vi.spyOn(auditApi, 'status').mockImplementation(() => httpError(500))
    renderWithProviders(<AuditLogPanel />)
    await waitFor(() => expect(document.querySelector('.ant-spin-spinning')).not.toBeNull()) // the table's loading spinner
    expect(screen.queryByText('这个范围内没有符合条件的记录')).not.toBeInTheDocument() // not "empty" while it is still loading
  })
})

describe('AuditLogPanel errors', () => {
  it('says the log could not be loaded and tries again on request', async () => {
    const list = vi.spyOn(auditApi, 'list').mockImplementation(() => httpError(500))
    vi.spyOn(auditApi, 'status').mockImplementation(() => httpError(500))
    renderWithProviders(<AuditLogPanel />)
    expect(await screen.findByText('审计日志加载失败')).toBeInTheDocument()
    list.mockResolvedValue(ok(pageOf([ev(1)])))
    await userEvent.click(screen.getByRole('button', { name: '重新加载' }))
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.queryByText('审计日志加载失败')).not.toBeInTheDocument()
  })

  it('quotes the server when it refuses the filter (400)', async () => {
    vi.spyOn(auditApi, 'list').mockImplementation(() => httpError(400, 'invalid parameter: ip is not an IP address'))
    vi.spyOn(auditApi, 'status').mockImplementation(() => httpError(500))
    renderWithProviders(<AuditLogPanel />)
    expect(await screen.findByText('筛选条件不被接受：invalid parameter: ip is not an IP address')).toBeInTheDocument()
  })

  it('shows the log without the status line when the status cannot be read', async () => {
    show(pageOf([ev(1)]), null)
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.queryByText(/保留期/)).not.toBeInTheDocument()
  })
})

describe('AuditLogPanel status', () => {
  it('shows the retention and the oldest event, and the problems only when there are some', async () => {
    show()
    expect(await screen.findByText(/保留期/)).toBeInTheDocument()
    expect(screen.getByText('365 天')).toBeInTheDocument()
    expect(screen.getByText(formatAuditTime('2026-01-02T03:04:05Z'))).toBeInTheDocument()
    expect(screen.queryByText(/已丢弃的查看记录/)).not.toBeInTheDocument()
    expect(screen.queryByText(/写入失败批次/)).not.toBeInTheDocument()
  })

  it('shows dropped views and failed batches when the recorder has had trouble', async () => {
    show(pageOf([ev(1)]), { ...STATUS, counters: { ...STATUS.counters, dropped_read: 12, failed_batches: 3 } })
    expect(await screen.findByText(/已丢弃的查看记录/)).toBeInTheDocument()
    expect(screen.getByText('12')).toBeInTheDocument()
    expect(screen.getByText(/写入失败批次/)).toBeInTheDocument()
    expect(screen.getByText('3')).toBeInTheDocument()
  })

  it('warns when auditing is switched off', async () => {
    show(pageOf([]), { ...STATUS, enabled: false })
    expect(await screen.findByText('审计记录功能已关闭，当前不会产生新记录。')).toBeInTheDocument()
    expect(screen.queryByText(/查看类请求没有被记录/)).not.toBeInTheDocument()
  })

  it('says that views are not recorded when reads are off', async () => {
    show(pageOf([]), { ...STATUS, log_reads: false })
    expect(await screen.findByText(/查看类请求没有被记录/)).toBeInTheDocument()
  })
})

describe('AuditLogPanel filters', () => {
  it('asks for the last 7 days, 20 to a page and nothing else at first', async () => {
    const list = show()
    await screen.findByText('张三')
    const p = list.mock.calls[0][0]
    expect(Object.keys(p).sort()).toEqual(['cursor', 'from', 'page_size', 'to'])
    expect(p.page_size).toBe(20)
    expect(p.cursor).toBeUndefined()
    const span = new Date(p.to!).getTime() - new Date(p.from!).getTime()
    expect(span).toBe(7 * 24 * 3600 * 1000)
  })

  it('sends each filter it is given', async () => {
    const list = show()
    await screen.findByText('张三')
    await choose('类别', '登录认证')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ category: 'auth' }))
    await userEvent.type(screen.getByRole('textbox', { name: '用户（姓名或账号）' }), '张三')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ user: '张三' }))
    await userEvent.type(screen.getByRole('textbox', { name: '关键词（路径、查询、说明）' }), '/api/x')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ q: '/api/x' }))
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await choose('动作', '登录失败')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ category: 'auth', action: 'login_failed' }))
    await choose('对象', '员工')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ resource: 'employees' }))
    await choose('结果', '被拒绝')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ outcome: 'denied' }))
    await userEvent.type(screen.getByRole('textbox', { name: 'IP 地址' }), '10.0.0.5')
    await waitFor(() => expect(lastParams(list)).toMatchObject({
      category: 'auth', action: 'login_failed', resource: 'employees', outcome: 'denied', user: '张三', ip: '10.0.0.5', q: '/api/x',
    }))
  })

  it('does not ask for each letter of a text filter, only after a pause', async () => {
    const list = show()
    await screen.findByText('张三')
    const before = list.mock.calls.length
    await userEvent.type(screen.getByRole('textbox', { name: '关键词（路径、查询、说明）' }), 'abcdef')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ q: 'abcdef' }))
    expect(list.mock.calls.length - before).toBeLessThanOrEqual(2)
  })

  it('does not send a half-typed IP address: it says so and keeps the export closed', async () => {
    const list = show()
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await userEvent.type(screen.getByRole('textbox', { name: 'IP 地址' }), '10.0.')
    expect(await screen.findByText('请输入完整有效的 IP 地址')).toBeInTheDocument()
    expect(list.mock.calls.every(([p]) => p.ip === undefined)).toBe(true)
    expect(screen.getByRole('button', { name: '导出 CSV', hidden: true })).toBeDisabled()
    expect(screen.queryByText('张三')).not.toBeInTheDocument() // no stale unfiltered rows left looking like a result
    await userEvent.type(screen.getByRole('textbox', { name: 'IP 地址' }), '0.5')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ ip: '10.0.0.5' }))
    expect(await screen.findByText('张三')).toBeInTheDocument()
  })

  it('offers a custom range that starts as the last 7 days, and refuses one longer than 92 days', async () => {
    const list = show()
    await screen.findByText('张三')
    await choose('时间范围', '自定义')
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    const from = screen.getByLabelText('开始时间') as HTMLInputElement
    const to = screen.getByLabelText('结束时间') as HTMLInputElement
    expect(from.value).not.toBe('')
    expect(to.value).not.toBe('')
    const calls = list.mock.calls.length
    fireEvent.change(from, { target: { value: '2020-01-01T00:00' } })
    expect(await screen.findByText('时间范围最长 92 天，请缩小范围')).toBeInTheDocument()
    expect(list.mock.calls.length).toBe(calls)
    expect(screen.getByRole('button', { name: '导出 CSV', hidden: true })).toBeDisabled()
    fireEvent.change(from, { target: { value: to.value } })
    fireEvent.change(to, { target: { value: '2000-01-01T00:00' } })
    expect(await screen.findByText('开始时间不能晚于结束时间')).toBeInTheDocument()
  })

  it('goes back to the first page when a filter changes', async () => {
    const list = show(pageOf([ev(1)], { has_more: true, next_cursor: 'c2' }))
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '下一页' }))
    await waitFor(() => expect(lastParams(list).cursor).toBe('c2'))
    await userEvent.click(screen.getByRole('button', { name: '更多筛选' }))
    await choose('结果', '失败')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ outcome: 'failure', cursor: undefined }))
    expect(screen.getByText(/第 1 页/)).toBeInTheDocument()
  })
})

describe('AuditLogPanel paging', () => {
  it('walks forward by cursor and back again, and says which page it is on', async () => {
    const list = vi.spyOn(auditApi, 'list').mockImplementation(async (p) => {
      if (p.cursor === 'c2') return ok(pageOf([ev(3, { user_name: '王五' })], { has_more: true, next_cursor: 'c3' }))
      if (p.cursor === 'c3') return ok(pageOf([ev(4, { user_name: '赵六' })]))
      return ok(pageOf([ev(1), ev(2, { user_name: '李四' })], { has_more: true, next_cursor: 'c2' }))
    })
    vi.spyOn(auditApi, 'status').mockImplementation(() => httpError(500))
    renderWithProviders(<AuditLogPanel />)
    await screen.findByText('张三')
    expect(screen.getByText('第 1 页，本页 2 条')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '上一页' })).toBeDisabled()

    await userEvent.click(screen.getByRole('button', { name: '下一页' }))
    expect(await screen.findByText('王五')).toBeInTheDocument()
    expect(screen.queryByText('张三')).not.toBeInTheDocument()
    expect(screen.getByText('第 2 页，本页 1 条')).toBeInTheDocument()
    expect(lastParams(list).cursor).toBe('c2')

    await userEvent.click(screen.getByRole('button', { name: '下一页' }))
    expect(await screen.findByText('赵六')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '下一页' })).toBeDisabled() // the last page

    await userEvent.click(screen.getByRole('button', { name: '上一页' }))
    expect(await screen.findByText('王五')).toBeInTheDocument()
    expect(lastParams(list).cursor).toBe('c2')
    await userEvent.click(screen.getByRole('button', { name: '上一页' }))
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(lastParams(list).cursor).toBeUndefined()
    expect(screen.getByRole('button', { name: '上一页' })).toBeDisabled()
  })

  it('asks for the page size it is given, from the first page', async () => {
    const list = show(pageOf([ev(1)], { has_more: true, next_cursor: 'c2' }))
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '下一页' }))
    await waitFor(() => expect(lastParams(list).cursor).toBe('c2'))
    await choose('每页条数', '50')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ page_size: 50, cursor: undefined }))
  })

  it('asks again when refreshed', async () => {
    const list = show()
    await screen.findByText('张三')
    const before = list.mock.calls.length
    await userEvent.click(screen.getByRole('button', { name: '刷新' }))
    await waitFor(() => expect(list.mock.calls.length).toBeGreaterThan(before))
  })
})

describe('AuditLogPanel detail', () => {
  it('opens the event on a click on its row, asking for it by id and time', async () => {
    show()
    const get = vi.spyOn(auditApi, 'get').mockResolvedValue(ok({ ...ev(1), employee_id: 9, roles: ['hr'], data_scope: 'all', user_agent: 'UA/1.0', details: { reason: 'wrong_password' } }))
    await userEvent.click(await screen.findByText('张三'))
    const drawer = await screen.findByRole('dialog')
    expect(get).toHaveBeenCalledWith(1, '2026-10-16T08:30:15Z')
    expect(await within(drawer).findByText('UA/1.0')).toBeInTheDocument()
    expect(within(drawer).getByText('req-abc')).toBeInTheDocument()
    expect(within(drawer).getByLabelText('详细信息')).toHaveTextContent('"reason": "wrong_password"')
    await userEvent.click(within(drawer).getByRole('button', { name: '关闭' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
  })
})

describe('AuditLogPanel export', () => {
  let click: ReturnType<typeof vi.spyOn>
  beforeEach(() => {
    window.URL.createObjectURL = vi.fn(() => 'blob:x')
    window.URL.revokeObjectURL = vi.fn()
    click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
  })

  it('exports with the filter in force (no cursor, no page size) and downloads the file', async () => {
    const list = show()
    const exportCsv = vi.spyOn(auditApi, 'exportCsv').mockResolvedValue({ blob: new Blob(['x']), truncated: false })
    await screen.findByText('张三')
    await choose('类别', '登录认证')
    await waitFor(() => expect(lastParams(list)).toMatchObject({ category: 'auth' }))
    await userEvent.click(screen.getByRole('button', { name: '导出 CSV' }))
    await waitFor(() => expect(exportCsv).toHaveBeenCalled())
    const sent = exportCsv.mock.calls[0][0] as Record<string, unknown>
    expect(sent).toMatchObject({ category: 'auth' })
    expect(sent.cursor).toBeUndefined()
    expect(sent.page_size).toBeUndefined()
    await waitFor(() => expect(click).toHaveBeenCalled())
    expect(await screen.findByText('已导出')).toBeInTheDocument()
  })

  it('warns that the file is cut when the server says so', async () => {
    show()
    vi.spyOn(auditApi, 'exportCsv').mockResolvedValue({ blob: new Blob(['x']), truncated: true })
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '导出 CSV' }))
    expect(await screen.findByText(/超过 50000 条，导出文件只含最新的 50000 条/)).toBeInTheDocument()
    expect(screen.queryByText('已导出')).not.toBeInTheDocument()
    expect(click).toHaveBeenCalled() // the part that fits is still given
  })

  it('says when the export failed, and downloads nothing', async () => {
    show()
    vi.spyOn(auditApi, 'exportCsv').mockImplementation(() => httpError(500))
    await screen.findByText('张三')
    await userEvent.click(screen.getByRole('button', { name: '导出 CSV' }))
    expect(await screen.findByText('导出失败，请稍后重试')).toBeInTheDocument()
    expect(click).not.toHaveBeenCalled()
  })
})
