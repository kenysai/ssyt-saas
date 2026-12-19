import { beforeEach, describe, expect, it, vi } from 'vitest'
import { Route, Routes } from 'react-router-dom'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { allocationApi } from '@/modules/allocation/api'
import { invoiceApi } from '@/modules/invoice/api'
import { projectApi, type Project } from '../api'
import { ProjectDetailPage } from './ProjectDetailPage'

const ok = <T,>(data: T) => ({ success: true as const, data })

const project: Project = {
  id: 7, client_id: 2, name: '星海银行移动端', code: 'P-7', status: 'active',
  start_date: '2025-01-06', end_date: '2026-12-31', contract_amount: 1200000, owner_id: 11,
  client: { id: 2, name: '星海银行股份有限公司', short_name: '星海', status: 'active' } as Project['client'],
  owner: { id: 11, name: '张三' },
} as Project

const at = (path: string) =>
  renderWithProviders(
    <Routes>
      <Route path="/projects/:id" element={<ProjectDetailPage />} />
    </Routes>,
    { route: path },
  )

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1800)
  useAuthStore.setState({ permissions: [], menus: [], user: null })
  vi.spyOn(projectApi, 'get').mockResolvedValue(ok(project))
})

describe('the project page', () => {
  it('names the project, its client by short name, and its dates', async () => {
    at('/projects/7')
    expect(await screen.findByText('星海银行移动端')).toBeInTheDocument()
    // the client reads by its short name; the full one is what the pointer shows
    expect(screen.getByTitle('星海银行股份有限公司')).toHaveTextContent('星海')
    expect(screen.getByText('2025-01-06')).toBeInTheDocument()
    expect(screen.getByText('张三')).toBeInTheDocument()
  })

  it('lists the team the way the drawer did, and asks for the ones who left only when told to', async () => {
    const list = vi.spyOn(allocationApi, 'listAssignments')
      .mockResolvedValueOnce(ok({
        items: [
          { id: 1, employee_id: 11, project_id: 7, is_tl: true, status: 'active', join_date: '2025-01-06', allocation_pct: 60,
            employee: { id: 11, name: '张三', position: '前端' } },
          { id: 2, employee_id: 12, project_id: 7, is_tl: false, status: 'active', join_date: '2025-02-01', allocation_pct: 100,
            employee: { id: 12, name: '李四', position: '后端' } },
        ], total: 2, page: 1, page_size: 200,
      } as never))
      .mockResolvedValueOnce(ok({
        items: [
          { id: 3, employee_id: 13, project_id: 7, is_tl: false, status: 'left', join_date: '2024-01-01', leave_date: '2024-12-31',
            employee: { id: 13, name: '王五', position: '测试' } },
        ], total: 1, page: 1, page_size: 200,
      } as never))

    at('/projects/7?tab=team')
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.getByText('李四')).toBeInTheDocument()
    // the TL mark sits on the row of the person who leads their 岗位
    const tlRow = (await screen.findByText('张三')).closest('tr') as HTMLElement
    expect(within(tlRow).getByText('TL')).toBeInTheDocument()
    // the 岗位 summary sits in one line above the table
    expect(screen.getByText('前端 1')).toBeInTheDocument()
    expect(list).toHaveBeenCalledTimes(1)

    await userEvent.click(screen.getByRole('checkbox', { name: '查看已离场人员' }))
    await waitFor(() => expect(list).toHaveBeenCalledTimes(2))
    expect(await screen.findByText('王五')).toBeInTheDocument()
  })

  it('offers the staffing actions to whoever runs the project, and to nobody else', async () => {
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({
      items: [{ id: 1, employee_id: 11, project_id: 7, is_tl: false, status: 'active', join_date: '2025-01-06',
        allocation_pct: 100, employee: { id: 11, name: '张三', position: '前端' } }],
      total: 1, page: 1, page_size: 200,
    } as never))

    // the project's owner, without any allocation permission
    useAuthStore.setState({ permissions: [], user: { employee_id: 11 } as never })
    const first = at('/projects/7?tab=team')
    expect(await screen.findByRole('button', { name: '加入项目' })).toBeInTheDocument()
    // the row actions name the person, so a screen reader (and a test) can tell the rows apart
    expect(await screen.findByRole('button', { name: '调整 张三' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '移出 张三' })).toBeInTheDocument()
    first.unmount()

    // somebody else, reading the same project
    useAuthStore.setState({ permissions: [], user: { employee_id: 999 } as never })
    at('/projects/7?tab=team')
    expect(await screen.findByText('张三')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '加入项目' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^调整/ })).not.toBeInTheDocument()
  })

  it('shows the invoices issued for the project, and the party they are made out to', async () => {
    // the invoice tool is its own menu; without it the tab is not offered at all
    useAuthStore.setState({ permissions: [], menus: ['menu:tools'], user: null })
    const list = vi.spyOn(invoiceApi, 'list').mockResolvedValue(ok({
      items: [{ id: 1, invoice_no: 'INV-001', invoice_date: '2025-03-01', bill_to_name: '星海银行股份有限公司', currency: 'CNY', total: '120000.00' }],
      total: 1, page: 1, page_size: 10,
    } as never))

    at('/projects/7?tab=invoices')
    expect(await screen.findByText('INV-001')).toBeInTheDocument()
    // each invoice reads as its own row: the number, the day it was issued, who it is made out to
    expect(screen.getByText(/星海银行股份有限公司/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '按本项目去开票' })).toBeInTheDocument()
    expect(list).toHaveBeenCalledWith(expect.objectContaining({ project_id: 7 }))
  })

  it('tells how the status got where it is: from where, to where, why, and by whom', async () => {
    vi.spyOn(projectApi, 'getStatusLogs').mockResolvedValue(ok([
      { id: 2, old_status: 'active', new_status: 'completed', reason: '验收通过', changed_at: '2025-06-01T10:00:00Z', changed_by: '张三' },
      { id: 1, old_status: null, new_status: 'active', changed_at: '2025-01-06T09:00:00Z', changed_by: '张三' },
    ] as never))

    at('/projects/7?tab=history')
    // the first change has no previous status: it reads as the project starting
    expect(await screen.findByText('初始')).toBeInTheDocument()
    // the header chip and the timeline both name the status the project is in now
    expect(screen.getAllByText('进行中').length).toBeGreaterThanOrEqual(2)
    expect(screen.getByText('原因：验收通过')).toBeInTheDocument()
  })

  it('orders the team by 岗位 with the TL first, and narrows it by name or employee number', async () => {
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue(ok({
      items: [
        { id: 1, employee_id: 11, project_id: 7, is_tl: false, status: 'active', join_date: '2025-01-06', allocation_pct: 100,
          employee: { id: 11, name: '赵六', position: '' } },
        { id: 2, employee_id: 12, project_id: 7, is_tl: false, status: 'active', join_date: '2025-01-06', allocation_pct: 100,
          employee: { id: 12, name: '李四', position: '研发工程师', employee_no: 'E002' } },
        { id: 3, employee_id: 13, project_id: 7, is_tl: true, status: 'active', join_date: '2025-01-06', allocation_pct: 50,
          employee: { id: 13, name: '王五', position: '研发工程师' } },
        { id: 4, employee_id: 14, project_id: 7, is_tl: false, status: 'active', join_date: '2025-01-06', allocation_pct: 100,
          employee: { id: 14, name: '张三', position: '测试工程师' } },
      ], total: 4, page: 1, page_size: 200,
    } as never))

    at('/projects/7?tab=team')
    await screen.findByText('赵六')
    const names = screen.getAllByRole('row').map((r) => ['张三', '李四', '王五', '赵六'].find((n) => r.textContent?.includes(n))).filter(Boolean)
    // 岗位 sorts the Chinese way (by pinyin: 测试 before 研发), the TL leads its own 岗位, an unset 岗位 comes last
    expect(names).toEqual(['张三', '王五', '李四', '赵六'])

    await userEvent.type(screen.getByPlaceholderText('搜索姓名或工号'), 'E002')
    expect(await screen.findByText('李四')).toBeInTheDocument()
    expect(screen.queryByText('赵六')).not.toBeInTheDocument()
  })
})
