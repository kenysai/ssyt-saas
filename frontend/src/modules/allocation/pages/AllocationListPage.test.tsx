import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { employeeApi } from '@/modules/employee/api'
import { departmentApi } from '@/modules/organization/api'
import { projectApi } from '@/modules/project/api'
import { allocationApi, type MonthlyAllocation } from '../api'
import { AllocationListPage } from './AllocationListPage'

const ok = <T,>(data: T) => ({ success: true as const, data })

const row = { employee_id: 1, employee_name: '程祥', month: '2026-11-01', total_pct: 0, is_valid: false, projects: [] } as MonthlyAllocation
const projects = [{ id: 2, name: '乙项目', code: '', status: 'active', client_id: 1, client_name: '客户' }]

// jsdom has no layout; give the grid a size so it renders its rows.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: ['allocation:view', 'allocation:edit'], user: { user_id: 'u', name: 'U', roles: ['x'] } })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

describe('AllocationListPage: joining a project', () => {
  it('puts the chosen person on the chosen project and reloads the list', async () => {
    const monthly = vi.spyOn(allocationApi, 'getMonthlyAllocations').mockResolvedValue(ok([row]) as never)
    vi.spyOn(allocationApi, 'getAllocationAnomalies').mockResolvedValue(ok({ month: '2026-11', issues: [] }) as never)
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 100 }) as never)
    vi.spyOn(employeeApi, 'options').mockResolvedValue(ok([]) as never)
    vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: [] }) as never)
    vi.spyOn(projectApi, 'options').mockResolvedValue(ok(projects) as never)
    const create = vi.spyOn(allocationApi, 'createAssignment').mockResolvedValue(ok({}) as never)

    renderWithProviders(<AllocationListPage />)
    await userEvent.click(await screen.findByLabelText('项目操作'))
    await userEvent.click(await screen.findByRole('button', { name: /加入新项目/ }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('combobox', { name: /项目/ }))
    await userEvent.click(await screen.findByRole('option', { name: '乙项目' }))
    const before = monthly.mock.calls.length
    await userEvent.click(within(dialog).getByRole('button', { name: '确认' }))

    await waitFor(() => expect(create).toHaveBeenCalled())
    expect(create.mock.calls[0][0]).toMatchObject({ employee_id: 1, project_id: 2, allocation_pct: 100 })
    await waitFor(() => expect(monthly.mock.calls.length).toBeGreaterThan(before))
  })
})
