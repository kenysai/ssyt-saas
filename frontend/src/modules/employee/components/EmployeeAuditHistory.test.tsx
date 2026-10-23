import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { employeeApi, type AuditLog } from '../api'
import { EmployeeAuditHistory } from './EmployeeAuditHistory'

const ok = <T,>(data: T) => ({ success: true as const, data })
const log = { id: 1, action: 'update', field_name: 'phone', old_value: '111', new_value: '222', changed_at: '2026-10-01T08:00:00Z', changed_by: 'admin' } as AuditLog

afterEach(() => vi.restoreAllMocks())

describe('EmployeeAuditHistory', () => {
  it('asks for the latest 20 changes of the employee and counts them in the title', async () => {
    const get = vi.spyOn(employeeApi, 'getAuditLogs').mockResolvedValue(ok({ items: [log], total: 1 }) as never)
    renderWithProviders(<EmployeeAuditHistory employeeId={7} />)
    expect(await screen.findByText('审计历史 (1条记录)')).toBeInTheDocument()
    expect(get).toHaveBeenCalledWith(7, 20)
  })

  it('lists what changed once it is opened', async () => {
    vi.spyOn(employeeApi, 'getAuditLogs').mockResolvedValue(ok({ items: [log], total: 1 }) as never)
    renderWithProviders(<EmployeeAuditHistory employeeId={7} />)
    await userEvent.click(await screen.findByRole('button'))
    expect(await screen.findByText('phone', { exact: false })).toBeInTheDocument()
    expect(screen.getByText(/111/)).toBeInTheDocument()
    expect(screen.getByText(/222/)).toBeInTheDocument()
  })

  it('says there are no records when nothing changed', async () => {
    vi.spyOn(employeeApi, 'getAuditLogs').mockResolvedValue(ok({ items: [], total: 0 }) as never)
    renderWithProviders(<EmployeeAuditHistory employeeId={7} />)
    await userEvent.click(await screen.findByRole('button'))
    expect(await screen.findByText('无记录')).toBeInTheDocument()
  })
})
