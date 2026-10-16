import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { auditApi, type AuditEvent, type AuditEventDetail } from '../api'
import { AuditEventDrawer } from './AuditEventDrawer'

const ok = <T,>(data: T) => ({ success: true as const, data })

const row: AuditEvent = {
  id: 7, occurred_at: '2026-10-16T08:30:15Z', category: 'auth', action: 'login_failed', outcome: 'failure',
  user_id: null, user_name: null, ip: '10.0.0.8', method: 'POST', route: '/api/auth/login/local', path: '/api/auth/login/local',
  query: '', resource: 'auth', resource_id: null, status: 401, duration_ms: 3, repeat_count: 1, summary: null, request_id: 'req-123',
}
const full: AuditEventDetail = { ...row, employee_id: null, roles: null, data_scope: null, user_agent: 'Mozilla/5.0', details: { attempted_username: 'alice', reason: 'wrong_password' } }

afterEach(() => vi.restoreAllMocks())

describe('AuditEventDrawer', () => {
  it('shows nothing while no event is chosen and does not ask the server', () => {
    const get = vi.spyOn(auditApi, 'get')
    renderWithProviders(<AuditEventDrawer event={null} onClose={() => undefined} />)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(get).not.toHaveBeenCalled()
  })

  it('shows the row at once, and then the rest of the event: browser and the formatted details', async () => {
    vi.spyOn(auditApi, 'get').mockResolvedValue(ok(full))
    renderWithProviders(<AuditEventDrawer event={row} onClose={() => undefined} />)
    const drawer = await screen.findByRole('dialog')
    expect(within(drawer).getByText('登录失败')).toBeInTheDocument()
    expect(within(drawer).getByText('登录认证')).toBeInTheDocument() // the category, which the list leaves to the filter
    expect(within(drawer).getByText('(login_failed)')).toBeInTheDocument()
    expect(within(drawer).getByText('匿名')).toBeInTheDocument()
    expect(within(drawer).getByText('POST /api/auth/login/local')).toBeInTheDocument()
    expect(within(drawer).getByText('401')).toBeInTheDocument()
    expect(within(drawer).getByText('req-123')).toBeInTheDocument()
    expect(await within(drawer).findByText('Mozilla/5.0')).toBeInTheDocument()
    const details = within(drawer).getByLabelText('详细信息')
    expect(details).toHaveTextContent('"attempted_username": "alice"')
    expect(details.textContent).toBe(JSON.stringify(full.details, null, 2))
    expect(within(drawer).queryByText('员工 ID')).not.toBeInTheDocument() // not known: not shown
  })

  it('says there are no details when there are none', async () => {
    vi.spyOn(auditApi, 'get').mockResolvedValue(ok({ ...full, details: null }))
    renderWithProviders(<AuditEventDrawer event={row} onClose={() => undefined} />)
    expect(await screen.findByText('没有更多详细信息')).toBeInTheDocument()
  })

  it('keeps the row when the rest cannot be loaded, says so and tries again on request', async () => {
    const get = vi.spyOn(auditApi, 'get').mockRejectedValue({ response: { status: 500 } })
    renderWithProviders(<AuditEventDrawer event={row} onClose={() => undefined} />)
    expect(await screen.findByText('加载详情失败')).toBeInTheDocument()
    expect(screen.getByText('req-123')).toBeInTheDocument()
    get.mockResolvedValue(ok(full))
    await userEvent.click(screen.getByRole('button', { name: '重新加载' }))
    expect(await screen.findByText('Mozilla/5.0')).toBeInTheDocument()
    expect(screen.queryByText('加载详情失败')).not.toBeInTheDocument()
  })

  it('shows a merged row with how many views it stands for, and the user with account and roles', async () => {
    vi.spyOn(auditApi, 'get').mockResolvedValue(ok({ ...full, user_id: 'u1', user_name: '张三', roles: ['hr', 'finance'], data_scope: 'all', employee_id: 12, repeat_count: 5 }))
    renderWithProviders(<AuditEventDrawer event={{ ...row, user_id: 'u1', user_name: '张三', repeat_count: 5 }} onClose={() => undefined} />)
    const drawer = await screen.findByRole('dialog')
    expect(within(drawer).getByText('5 次相同的查看已合并')).toBeInTheDocument()
    expect(await within(drawer).findByText('hr, finance')).toBeInTheDocument()
    expect(within(drawer).getByText('u1')).toBeInTheDocument()
    expect(within(drawer).getByText('12')).toBeInTheDocument()
  })

  it('copies the request id', async () => {
    vi.spyOn(auditApi, 'get').mockResolvedValue(ok(full))
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    renderWithProviders(<AuditEventDrawer event={row} onClose={() => undefined} />)
    await userEvent.click(await screen.findByRole('button', { name: '复制' }))
    expect(writeText).toHaveBeenCalledWith('req-123')
    expect(await screen.findByText('已复制请求 ID')).toBeInTheDocument()
  })
})
