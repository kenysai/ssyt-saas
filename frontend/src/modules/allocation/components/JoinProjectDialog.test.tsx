import { afterEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { projectApi } from '@/modules/project/api'
import { allocationApi, type ProjectAssignment } from '../api'
import { JoinProjectDialog } from './JoinProjectDialog'

const ok = <T,>(data: T) => ({ success: true as const, data })

const current = (id: number, projectId: number, name: string, pct: number) =>
  ({ id, employee_id: 1, project_id: projectId, status: 'active', join_date: '2024-01-01', allocation_pct: pct, project: { id: projectId, name } }) as ProjectAssignment

const projects = [
  { id: 1, name: '甲项目', code: 'P-1', status: 'active', client_id: 1, client_name: '客户' },
  { id: 2, name: '乙项目', code: '', status: 'active', client_id: 1, client_name: '客户' },
  { id: 3, name: '丙项目', code: '', status: 'active', client_id: 1, client_name: '客户' },
  { id: 9, name: '已完项目', code: '', status: 'completed', client_id: 1, client_name: '客户' },
]

const as = (permissions: string[]) => useAuthStore.setState({ permissions, user: { user_id: 'u', name: 'U', roles: ['x'] } })

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

const show = (assignments: ProjectAssignment[] = []) => {
  vi.spyOn(projectApi, 'options').mockResolvedValue(ok(projects) as never)
  // the server only ever returns active ones for status=active, so mirror that here
  const active = assignments.filter((a) => a.status === 'active')
  vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: active, total: active.length, page: 1, page_size: 100 }) as never)
  renderWithProviders(<JoinProjectDialog employee={{ id: 1, name: '程祥' }} onClose={() => {}} onDone={() => {}} />)
}

// antd keeps the clickable option in the popup and a hidden copy in the combobox's own listbox, so the option is
// picked the way the conventions describe: by the title the popup draws it with.
const pick = async (name: string) => {
  await userEvent.click(screen.getByRole('combobox', { name: /项目/ }))
  await userEvent.click(await screen.findByTitle(name))
}
// the projects the popup offers, in its order
const offeredOptions = async () => {
  await userEvent.click(screen.getByRole('combobox', { name: /项目/ }))
  const nodes = await waitFor(() => {
    const found = Array.from(document.querySelectorAll('.ant-select-item-option'))
    if (found.length === 0) throw new Error('the project list is not open')
    return found
  })
  return nodes.map((node) => node.getAttribute('title'))
}

describe('JoinProjectDialog', () => {
  it('keeps a project given by the caller fixed and splits with the one already held', async () => {
    as(['allocation:edit'])
    const create = vi.spyOn(allocationApi, 'createAssignment').mockResolvedValue(ok({}) as never)
    const options = vi.spyOn(projectApi, 'options').mockResolvedValue(ok(projects) as never)
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({ items: [current(70, 2, '乙项目', 100)], total: 1, page: 1, page_size: 100 }) as never)
    renderWithProviders(<JoinProjectDialog employee={{ id: 1, name: '程祥' }} project={projects[2]} onClose={() => {}} onDone={() => {}} />)
    const field = screen.getByRole('combobox', { name: /项目/ })
    expect(field).toHaveValue('丙项目')
    expect(field).toBeDisabled()
    expect(options).not.toHaveBeenCalled()
    const confirm = screen.getByRole('button', { name: '确认' })
    await waitFor(() => expect(confirm).toBeEnabled())
    await userEvent.click(confirm)
    await waitFor(() => expect(create).toHaveBeenCalled())
    expect(create.mock.calls[0][0]).toMatchObject({ employee_id: 1, project_id: 3, allocation_pct: 50, rebalance: [{ assignment_id: 70, allocation_pct: 50 }] })
  })

  it('joins at 100% when the person has no other project, offering only open ones', async () => {
    as(['allocation:edit'])
    const create = vi.spyOn(allocationApi, 'createAssignment').mockResolvedValue(ok({}) as never)
    show()
    await userEvent.click(screen.getByRole('combobox', { name: /项目/ }))
    expect(screen.queryByTitle('已完项目')).not.toBeInTheDocument()
    await userEvent.click(await screen.findByTitle('甲项目 (P-1)'))
    expect(screen.getByText('该员工当前没有并行项目，占比默认 100%')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    await waitFor(() => expect(create).toHaveBeenCalled())
    expect(create.mock.calls[0][0]).toMatchObject({ employee_id: 1, project_id: 1, allocation_pct: 100 })
    expect(create.mock.calls[0][0].rebalance).toBeUndefined()
  })

  it('leaves out the project the person is already on, and the ones that are over', async () => {
    as(['allocation:edit'])
    show([current(70, 2, '乙项目', 100)])
    await waitFor(() => expect(allocationApi.listAssignments).toHaveBeenCalled())
    const offered = await offeredOptions()
    expect(offered).toEqual(['甲项目 (P-1)', '丙项目'])
  })

  it('asks for a split that adds up to 100% before it will submit', async () => {
    as(['allocation:edit'])
    const create = vi.spyOn(allocationApi, 'createAssignment').mockResolvedValue(ok({}) as never)
    show([current(70, 2, '乙项目', 100)])
    await waitFor(() => expect(allocationApi.listAssignments).toHaveBeenCalled())
    await pick('丙项目')
    // the new project and the running one are split evenly
    const confirm = screen.getByRole('button', { name: '确认' })
    await waitFor(() => expect(confirm).toBeEnabled())
    await userEvent.click(confirm)
    await waitFor(() => expect(create).toHaveBeenCalled())
    const body = create.mock.calls[0][0]
    expect(body.allocation_pct).toBe(50)
    expect(body.rebalance).toEqual([{ assignment_id: 70, allocation_pct: 50 }])
  })

  it('names the ended assignment when the new period clashes with it', async () => {
    as(['allocation:edit'])
    const clash = { response: { data: { error: { details: { reason: 'overlaps_ended_assignment', project: '乙项目', join_date: '2024-01-01', end_date: '2024-06-30' } } } } }
    vi.spyOn(allocationApi, 'createAssignment').mockRejectedValue(clash)
    show()
    await pick('甲项目 (P-1)')
    await userEvent.click(screen.getByRole('button', { name: '确认' }))
    // the message is the toast's: the project list behind the dialog still holds the name too
    expect(await within(await screen.findByTestId('toast-region')).findByText(/乙项目/)).toBeInTheDocument()
  })

  it('cannot be submitted before a project is chosen', async () => {
    as(['allocation:edit'])
    show()
    await waitFor(() => expect(screen.getByLabelText(/^加入日期/)).not.toHaveValue(''))
    expect(screen.getByRole('button', { name: '确认' })).toBeDisabled()
  })
})
