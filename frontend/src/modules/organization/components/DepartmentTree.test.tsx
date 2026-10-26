import type { ReactNode } from 'react'
import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { renderWithProviders } from '@/test/render'
import { departmentApi, type Department } from '../api'
import { DepartmentTree } from './DepartmentTree'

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

const dept = (id: number, name: string, children: Department[] = [], member_count = 0, extra: Partial<Department> = {}) =>
  ({ id, name, order_index: id, created_at: '', updated_at: '', children, member_count, ...extra }) as Department
const tree = [dept(1, '研发部', [], 4), dept(2, '销售部', [dept(3, '华东销售', [], 2)], 1)]

const ok = <T,>(data: T) => ({ success: true as const, data })
const apiError = (status: number, code: string) =>
  Promise.reject({ response: { status, data: { success: false, error: { code, message: 'server text' } } } })

// Drop department `id` on department `overId`: the pointer's place in a 100px-high row picks the zone
// (10: before it, 50: inside it, 90: after it).
const drop = (id: number, overId: number, y: 10 | 50 | 90) =>
  act(() => dragEnd!({ active: { id }, over: { id: overId, rect: { top: 0, height: 100 } }, activatorEvent: { clientY: y }, delta: { y: 0 } }))

afterEach(() => {
  vi.restoreAllMocks()
  dragEnd = undefined
})

const handlers = { onSelect: vi.fn(), onAdd: vi.fn(), onEdit: vi.fn(), onDelete: vi.fn() }
beforeEach(() => Object.values(handlers).forEach((h) => h.mockClear()))

const show = async (props: Partial<React.ComponentProps<typeof DepartmentTree>> = {}) => {
  renderWithProviders(<DepartmentTree departments={tree} canEdit {...handlers} {...props} />)
  await screen.findByText('研发部')
}

describe('DepartmentTree moving a department', () => {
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

describe('DepartmentTree browsing', () => {
  it('shows the people of each department with those of everything below it', async () => {
    await show()
    expect(within(screen.getByTestId('dept-row-1')).getByText('4')).toBeInTheDocument()
    expect(within(screen.getByTestId('dept-row-2')).getByText('3')).toBeInTheDocument() // 1 of its own + 2 below
    expect(within(screen.getByTestId('dept-row-3')).getByText('2')).toBeInTheDocument()
  })

  it('selects a department when its row is chosen, by mouse or by keyboard, and marks the selected one', async () => {
    await show({ selectedId: 2 })
    expect(screen.getByTestId('dept-row-2')).toHaveAttribute('aria-selected', 'true')
    expect(screen.getByTestId('dept-row-1')).toHaveAttribute('aria-selected', 'false')
    await userEvent.click(screen.getByText('研发部'))
    expect(handlers.onSelect).toHaveBeenCalledWith(1)
    screen.getByTestId('dept-row-2').focus()
    await userEvent.keyboard('{Enter}')
    expect(handlers.onSelect).toHaveBeenCalledWith(2)
  })

  it('folds a department away with its sub-departments, and opens it again', async () => {
    await show()
    expect(screen.getByText('华东销售')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: '收起 销售部' }))
    expect(screen.queryByText('华东销售')).not.toBeInTheDocument()
    expect(handlers.onSelect).not.toHaveBeenCalled() // folding is not choosing
    await userEvent.click(screen.getByRole('button', { name: '展开 销售部' }))
    expect(screen.getByText('华东销售')).toBeInTheDocument()
  })

  it('marks a hidden department', async () => {
    await show({ departments: [dept(1, '研发部', [], 0, { hide_dept: true })] })
    expect(within(screen.getByTestId('dept-row-1')).getByTitle('隐藏')).toBeInTheDocument()
  })
})

describe('DepartmentTree managing in place', () => {
  it('hands the department to add a sub-department, edit and delete through the actions menu, without choosing the row', async () => {
    await show()
    const row = screen.getByTestId('dept-row-2')
    const menuBtn = within(row).getByRole('button', { name: '操作 销售部' })

    await userEvent.click(menuBtn)
    await userEvent.click(await screen.findByRole('menuitem', { name: '添加子部门' }))
    expect(handlers.onAdd).toHaveBeenCalledWith(2)

    await userEvent.click(menuBtn)
    await userEvent.click(await screen.findByRole('menuitem', { name: '编辑' }))
    expect(handlers.onEdit).toHaveBeenCalledWith(expect.objectContaining({ id: 2 }))

    await userEvent.click(menuBtn)
    await userEvent.click(await screen.findByRole('menuitem', { name: '删除' }))
    expect(handlers.onDelete).toHaveBeenCalledWith(expect.objectContaining({ id: 2 }))

    expect(handlers.onSelect).not.toHaveBeenCalled()
  })

  it('offers only browsing without the edit right: no handle, no buttons, no drag hint', async () => {
    await show({ canEdit: false })
    expect(screen.queryByRole('button', { name: /拖动/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /操作/ })).not.toBeInTheDocument()
    expect(screen.queryByText(/拖/)).not.toBeInTheDocument()
  })

  it('says there is nothing when there are no departments', async () => {
    renderWithProviders(<DepartmentTree departments={[]} canEdit {...handlers} />)
    expect(await screen.findByText('暂无记录')).toBeInTheDocument()
  })
})
