import type { ReactNode } from 'react'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { employeeApi } from '@/modules/employee/api'
import { departmentApi, type Department } from '../api'
import { DepartmentSettings } from './DepartmentSettings'

// jsdom cannot drag: the page's DndContext hands its drop handler to the test, which drops by calling it.
type DragEnd = (e: unknown) => void
let dragEnd: DragEnd | undefined
vi.mock('@dnd-kit/core', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@dnd-kit/core')>()
  return {
    ...actual,
    DndContext: ({ children, onDragEnd }: { children: ReactNode; onDragEnd: DragEnd }) => {
      dragEnd = onDragEnd
      return <>{children}</>
    },
  }
})

const dept = (id: number, name: string, children: Department[] = []) =>
  ({ id, name, order_index: id, created_at: '', updated_at: '', children }) as Department
const tree = [dept(1, '研发部'), dept(2, '销售部', [dept(3, '华东销售')])]

const ok = <T,>(data: T) => ({ success: true as const, data })
const apiError = (status: number, code: string) =>
  Promise.reject({ response: { status, data: { success: false, error: { code, message: 'server text' } } } })

// Drop department `id` on department `overId`: the pointer's place in a 100px-high row picks the zone
// (10: before it, 50: inside it, 90: after it).
const drop = (id: number, overId: number, y: 10 | 50 | 90) =>
  act(() => dragEnd!({ active: { id }, over: { id: overId, rect: { top: 0, height: 100 } }, activatorEvent: { clientY: y }, delta: { y: 0 } }))

beforeEach(() => {
  useAuthStore.setState({ permissions: ['department:edit'], user: null })
  vi.spyOn(departmentApi, 'tree').mockResolvedValue(ok({ departments: tree }))
  vi.spyOn(employeeApi, 'list').mockResolvedValue(ok({ items: [], total: 0, page: 1, page_size: 1000 }) as never)
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
  dragEnd = undefined
})

const show = async () => {
  renderWithProviders(<DepartmentSettings />)
  await screen.findByText('研发部')
}

describe('DepartmentSettings moving a department', () => {
  it('reorders siblings straight away', async () => {
    const move = vi.spyOn(departmentApi, 'move').mockResolvedValue(ok(tree[0]))
    await show()
    await drop(1, 2, 90)
    await waitFor(() => expect(move).toHaveBeenCalledWith(1, { parent_id: null, index: 1 }))
    expect(await screen.findByText('部门已移动')).toBeInTheDocument()
  })

  it('says the tree changed meanwhile when the server answers DEPARTMENT_CHANGED', async () => {
    vi.spyOn(departmentApi, 'move').mockImplementation(() => apiError(409, 'DEPARTMENT_CHANGED'))
    await show()
    await drop(1, 2, 90)
    expect(await screen.findByText('部门在移动过程中被修改，请刷新后重试')).toBeInTheDocument()
    expect(screen.queryByText('移动部门失败')).not.toBeInTheDocument()
  })

  it('says why a move under another department was refused (DEPARTMENT_CYCLE) after the confirmation', async () => {
    vi.spyOn(departmentApi, 'move').mockImplementation(() => apiError(400, 'DEPARTMENT_CYCLE'))
    await show()
    await drop(1, 2, 50)
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByText(/把“研发部”移到“销售部”下/)).toBeInTheDocument()
    await userEvent.click(within(dialog).getByRole('button', { name: '确认' }))
    expect(await screen.findByText('不能把部门移到它自己或它的下级部门下')).toBeInTheDocument()
  })

  it('falls back to the general failure when the answer carries no code', async () => {
    vi.spyOn(departmentApi, 'move').mockRejectedValue(new Error('Network Error'))
    await show()
    await drop(1, 2, 90)
    expect(await screen.findByText('移动部门失败')).toBeInTheDocument()
  })
})
