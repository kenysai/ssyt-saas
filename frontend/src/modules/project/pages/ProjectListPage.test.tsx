import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { clientApi, projectApi, type Project } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { allocationApi, type ProjectAssignment } from '@/modules/allocation/api'
import { departmentApi } from '@/modules/organization/api'
import { invoiceApi, type Invoice } from '@/modules/invoice/api'
import { ProjectListPage } from './ProjectListPage'

const sampleProjects: Project[] = [
  { id: 1, client_id: 1, name: '待启动项目', status: 'pending', created_at: '2026-01-01', updated_at: '2026-01-01' },
  { id: 2, client_id: 1, name: '进行中项目', status: 'active', bu: { id: 10, name: 'BU1' }, created_at: '2026-01-01', updated_at: '2026-01-01' },
]

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: ['project:view', 'project:create', 'project:edit', 'project:delete'], user: null })
  vi.spyOn(projectApi, 'list').mockResolvedValue({ success: true, data: { items: sampleProjects, total: sampleProjects.length, page: 1, pageSize: 20 } })
  vi.spyOn(clientApi, 'list').mockResolvedValue({ success: true, data: { items: [{ id: 1, name: '测试客户', status: 'active', created_at: '2026-01-01', updated_at: '2026-01-01' }], total: 1, page: 1, pageSize: 1000 } })
  vi.spyOn(departmentApi, 'tree').mockResolvedValue({
    success: true,
    data: {
      departments: [{ id: 10, name: 'BU1', order_index: 1, member_count: 5, children: [], created_at: '2026-01-01', updated_at: '2026-01-01' }],
    },
  })
  vi.spyOn(employeeApi, 'options').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(projectApi, 'invoiceParties').mockResolvedValue({
    success: true,
    data: [{ id: 7, name: 'ACME Saigon', address: '1 Road', note: '', use_count: 1 }],
  })
})

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

// The combobox of the field labelled exactly so ("客户", "开票抬头"): an antd field takes its name from the `<label for>`
// that Field ties to its input, and a string name is matched against the whole name ("开票抬头" is a prefix of
// "开票抬头名称" and so does not match it).
const controlOf = (scope: HTMLElement, label: string) =>
  within(scope).getByRole('combobox', { name: label })

// antd keeps the chosen text in the box around the combobox input, whose own value is always empty.
const selectBox = (input: HTMLElement) => input.closest('.ant-select') as HTMLElement
// Opens the select around `input` and returns its dropdown. A closed dropdown stays mounted, so the open
// one is followed through the input's own aria-controls.
const openSelect = async (input: HTMLElement) => {
  if (input.getAttribute('aria-controls') === null) await userEvent.click(selectBox(input))
  return waitFor(() => {
    const listId = input.getAttribute('aria-controls')
    const dropdown = listId ? document.getElementById(listId)?.closest('.ant-select-dropdown') : null
    if (!dropdown) throw new Error('the select did not open')
    return dropdown as HTMLElement
  })
}
// antd lays the pickable entries out as `.ant-select-item-option[title]`; its role="option" nodes are the
// copy that exists for assistive tech, and clicking those changes nothing.
const choose = async (input: HTMLElement, option: string | RegExp) => {
  const dropdown = await openSelect(input)
  await userEvent.click(within(dropdown).getByTitle(option))
}

describe('ProjectListPage: project status display and menu', () => {
  it('renders clean status chips without embedded svg icons in the table', async () => {
    renderWithProviders(<ProjectListPage />)
    const pendingRow = (await screen.findByText('待启动项目')).closest('tr') as HTMLElement
    const activeRow = (await screen.findByText('进行中项目')).closest('tr') as HTMLElement

    const pendingChip = within(pendingRow).getByText('待启动').closest('.ant-tag') as HTMLElement
    const activeChip = within(activeRow).getByText('进行中').closest('.ant-tag') as HTMLElement

    expect(pendingChip).toBeInTheDocument()
    expect(pendingChip.querySelector('.anticon')).toBeNull()
    expect(activeChip).toHaveClass('ant-tag-blue')
    expect(activeChip.querySelector('.anticon')).toBeNull()
  })

  it('shows colored status dots in the change-status menu for allowed transitions', async () => {
    renderWithProviders(<ProjectListPage />)
    const activeRow = (await screen.findByText('进行中项目')).closest('tr') as HTMLElement
    await userEvent.click(within(activeRow).getByTitle('更改项目状态'))

    const menu = await screen.findByRole('menu')
    expect(within(menu).getByText('已完成')).toBeInTheDocument()
    expect(within(menu).getByText('暂停')).toBeInTheDocument()
    expect(within(menu).getByText('已取消')).toBeInTheDocument()
    expect(within(menu).getByTestId('status-dot-completed')).toBeInTheDocument()
    expect(within(menu).getByTestId('status-dot-on_hold')).toBeInTheDocument()
    expect(within(menu).getByTestId('status-dot-cancelled')).toBeInTheDocument()
  })

  it('renders a compact grouped form in the create and edit dialogs', async () => {
    renderWithProviders(<ProjectListPage />)
    await screen.findByText('待启动项目')

    await userEvent.click(screen.getByRole('button', { name: '新建项目' }))
    const createDialog = await screen.findByRole('dialog', { name: '新建项目' })
    expect(within(createDialog).getByText('基本信息')).toBeInTheDocument()
    expect(within(createDialog).getByText('周期与结算')).toBeInTheDocument()
    expect(within(createDialog).getByLabelText(/项目名称/)).toBeInTheDocument()
    expect(within(createDialog).getByLabelText('项目编码')).toBeInTheDocument()
    expect(within(createDialog).getByLabelText('开始日期')).toBeInTheDocument()
    expect(within(createDialog).getByLabelText('预计结束日期')).toBeInTheDocument()
    expect(within(createDialog).getByLabelText('结束日期')).toBeInTheDocument()
    await userEvent.click(within(createDialog).getByRole('button', { name: '取消' }))

    const activeRow = screen.getByText('进行中项目').closest('tr') as HTMLElement
    await userEvent.click(within(activeRow).getByTitle('编辑'))
    const editDialog = await screen.findByRole('dialog', { name: '编辑项目' })
    expect(within(editDialog).getByText('基本信息')).toBeInTheDocument()
    expect(within(editDialog).getByText('周期与结算')).toBeInTheDocument()
    expect(within(editDialog).getByDisplayValue('进行中项目')).toBeInTheDocument()
  })

  it('says under each field what is missing, and sends nothing', async () => {
    const create = vi.spyOn(projectApi, 'create')
    renderWithProviders(<ProjectListPage />)
    await screen.findByText('待启动项目')

    await userEvent.click(screen.getByRole('button', { name: '新建项目' }))
    const dialog = await screen.findByRole('dialog', { name: '新建项目' })
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))

    // 项目名称, 客户 and 所属BU are empty: the words the submit check used to toast are said under each of them
    expect(await within(dialog).findAllByText('请填写必填字段')).toHaveLength(3)
    expect(create).not.toHaveBeenCalled()
  })

  it('keeps a project whose BU is missing in the dialog, saying so under the field', async () => {
    const update = vi.spyOn(projectApi, 'update')
    renderWithProviders(<ProjectListPage />)
    const row = (await screen.findByText('待启动项目')).closest('tr') as HTMLElement

    await userEvent.click(within(row).getByTitle('编辑'))
    const dialog = await screen.findByRole('dialog', { name: '编辑项目' })
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))

    expect(await within(dialog).findByText('请填写必填字段')).toBeInTheDocument()
    expect(update).not.toHaveBeenCalled()
  })

  it('files the project under a saved invoicing entity, or a new one typed in the form', async () => {
    const create = vi.spyOn(projectApi, 'create').mockResolvedValue({ success: true, data: sampleProjects[0] })
    renderWithProviders(<ProjectListPage />)
    await screen.findByText('待启动项目')

    // picked from the saved entities: the project points at it
    await userEvent.click(screen.getByRole('button', { name: '新建项目' }))
    let dialog = await screen.findByRole('dialog', { name: '新建项目' })
    expect(within(dialog).getByText('开票信息')).toBeInTheDocument()
    await userEvent.type(within(dialog).getByLabelText(/项目名称/), '选取抬头的项目')
    await choose(controlOf(dialog, '客户'), '测试客户')
    await choose(controlOf(dialog, '所属BU'), 'BU1')
    await choose(controlOf(dialog, '开票抬头'), /ACME Saigon/)
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    expect(create).toHaveBeenCalledWith(expect.objectContaining({ invoice_party_id: 7 }))
    expect(create.mock.calls[0][0]).not.toHaveProperty('invoice_party')

    // typed in: the entity travels with the project, so the server can save it
    // (antd keeps a closed modal in the DOM and hides it, so the dialog is gone from the a11y tree rather than removed)
    await waitFor(() => expect(screen.queryByRole('dialog', { name: '新建项目' })).not.toBeInTheDocument())
    await userEvent.click(screen.getByRole('button', { name: '新建项目' }))
    dialog = await screen.findByRole('dialog', { name: '新建项目' })
    await userEvent.type(within(dialog).getByLabelText(/项目名称/), '新建抬头的项目')
    await choose(controlOf(dialog, '客户'), '测试客户')
    await choose(controlOf(dialog, '所属BU'), 'BU1')
    await choose(controlOf(dialog, '开票抬头'), /新建抬头/)
    await userEvent.type(within(dialog).getByLabelText(/抬头名称/), 'ACME Hanoi')
    await userEvent.type(within(dialog).getByLabelText('注册地址'), '2 Road')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    expect(create).toHaveBeenLastCalledWith(expect.objectContaining({
      invoice_party: { name: 'ACME Hanoi', address: '2 Road', note: '' },
    }))
  })

  it('attaches invoices that were issued without a project to the one opened in the drawer', async () => {
    vi.spyOn(projectApi, 'get').mockResolvedValue({ success: true, data: sampleProjects[1] })
    const issued: Invoice = {
      id: 11, invoice_no: '2026080701SH', invoice_date: '2026-08-07', currency: 'USD',
      bill_to_name: 'ACME Saigon', subtotal: 100, tax_amount: 0, shipping: 0, total: 100,
      status: 'issued', void_reason: null, created_by: 'u-1', created_by_name: 'Admin',
      created_at: '2026-08-07T00:00:00Z', project_id: null, project_name: '', party_id: 7,
    }
    // The drawer lists the invoices of this project; the picker searches every invoice the caller can read.
    vi.spyOn(invoiceApi, 'list').mockImplementation(async (params) => ({
      success: true,
      data: params?.project_id
        ? { items: [], total: 0, page: 1, page_size: 10 }
        : { items: [issued], total: 1, page: 1, page_size: 50 },
    }))
    const setProject = vi.spyOn(invoiceApi, 'setProject').mockResolvedValue({ success: true, data: issued })
    // The invoicing block of the drawer belongs to the tools menu.
    useAuthStore.setState({ menus: ['menu:tools'] })

    renderWithProviders(<ProjectListPage />)
    await userEvent.click(await screen.findByText('进行中项目'))
    await userEvent.click(await screen.findByRole('button', { name: '关联已有发票' }))

    const dialog = await screen.findByRole('dialog', { name: /关联已有发票/ })
    // The picker opens on the invoices themselves: a keyword taken from the project hid every one of them.
    expect(invoiceApi.list).not.toHaveBeenCalledWith(expect.objectContaining({ keyword: expect.any(String) }))
    await choose(within(dialog).getByRole('combobox'), /2026080701SH/)
    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))

    expect(setProject).toHaveBeenCalledWith(11, 2)
    useAuthStore.setState({ menus: [] })
  })

  it('renders status history timeline chips inside a block wrapper without DOM nesting warnings', async () => {
    vi.spyOn(projectApi, 'get').mockResolvedValue({ success: true, data: sampleProjects[1] })
    vi.spyOn(projectApi, 'getStatusLogs').mockResolvedValue({
      success: true,
      data: [{ id: 1, project_id: 2, old_status: 'pending', new_status: 'active', changed_at: '2026-01-02T00:00:00Z' }],
    })
    const consoleError = vi.spyOn(console, 'error')

    renderWithProviders(<ProjectListPage />)
    await userEvent.click(await screen.findByText('进行中项目'))

    // the history chips sit in the timeline, which is a list; the table's status column has one too
    const drawer = await screen.findByRole('dialog')
    const chip = (await within(drawer).findByText('待启动')).closest('.ant-tag') as HTMLElement
    expect(chip.closest('ol')).not.toBeNull()
    // and not inside a paragraph, which a block inside a <p> would break
    expect(chip.closest('p')).toBeNull()
    expect(consoleError.mock.calls.some((args) => args.some((a) => String(a).includes('validateDOMNesting')))).toBe(false)
  })

  it('searches the project members by name or employee no., and keeps batch-allocation notes out of 跟进记录', async () => {
    vi.spyOn(projectApi, 'list').mockResolvedValue({
      success: true,
      data: { items: [{ ...sampleProjects[1], member_count: 2 }], total: 1, page: 1, pageSize: 20 },
    })
    const members = [
      {
        id: 11, employee_id: 1, project_id: 2, status: 'active', join_date: '2026-01-01', allocation_pct: 50,
        notes: '批量分配 2026-10-12：按部门关联的项目', created_at: '2026-01-01', updated_at: '2026-01-01',
        employee: { id: 1, name: '张三', employee_no: 'E001' },
      },
      {
        id: 12, employee_id: 2, project_id: 2, status: 'active', join_date: '2026-02-01', allocation_pct: 50,
        tracking_note_count: 1, latest_tracking_note: '已完成 L1 答辩', created_at: '2026-01-01', updated_at: '2026-01-01',
        employee: { id: 2, name: '李四', employee_no: 'E002' },
      },
      {
        id: 13, employee_id: 3, project_id: 2, status: 'left', join_date: '2025-08-01', leave_date: '2026-03-31',
        allocation_pct: 100, created_at: '2025-08-01', updated_at: '2026-03-31',
        employee: { id: 3, name: '王五', employee_no: 'E003' },
      },
    ] as ProjectAssignment[]
    const listAssignments = vi.spyOn(allocationApi, 'listAssignments').mockImplementation(async (params) => {
      const items = members.filter((m) => (params?.status ? m.status === params.status : m.status !== params?.exclude_status))
      return { success: true, data: { items, total: items.length, page: 1, pageSize: 200 } }
    })
    vi.spyOn(projectApi, 'get').mockResolvedValue({ success: true, data: sampleProjects[1] })
    vi.spyOn(projectApi, 'getStatusLogs').mockResolvedValue({ success: true, data: [] })

    renderWithProviders(<ProjectListPage />)
    const activeRow = (await screen.findByText('进行中项目')).closest('tr') as HTMLElement
    await userEvent.click(within(activeRow).getByText('2'))
    const dialog = await screen.findByRole('dialog')

    // the count opens the drawer on the team tab; the stints that ended are not fetched until the button asks for them
    expect(within(dialog).getByRole('tab', { name: '团队' })).toHaveAttribute('aria-selected', 'true')
    expect(await within(dialog).findByText('在项目 · 2')).toBeInTheDocument()
    expect(within(dialog).queryByText('王五')).toBeNull()
    expect(listAssignments).not.toHaveBeenCalledWith(expect.objectContaining({ status: 'left' }))
    expect(listAssignments).toHaveBeenCalledWith(expect.objectContaining({ project_id: 2, exclude_status: 'left' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '查看已离场人员' }))
    expect(await within(dialog).findByText('已离场 · 1')).toBeInTheDocument()
    expect(listAssignments).toHaveBeenCalledWith(expect.objectContaining({ project_id: 2, status: 'left' }))
    expect(within(dialog).getByText('共 2 人，合计 1.0 人')).toBeInTheDocument()
    const leftRow = within(dialog).getByText('王五').closest('tr') as HTMLElement
    expect(leftRow).toHaveTextContent('2026-03-31')
    expect(within(leftRow).queryByLabelText('移出项目 王五')).toBeNull()

    const zhangRow = within(dialog).getByText('张三').closest('tr') as HTMLElement
    const liRow = within(dialog).getByText('李四').closest('tr') as HTMLElement
    expect(zhangRow).not.toHaveTextContent('批量分配')
    expect(liRow).toHaveTextContent('已完成 L1 答辩')

    const search = within(dialog).getByPlaceholderText('搜索姓名或工号')
    await userEvent.type(search, '李')
    expect(within(dialog).queryByText('张三')).not.toBeInTheDocument()
    expect(within(dialog).getByText('李四')).toBeInTheDocument()

    await userEvent.clear(search)
    await userEvent.type(search, 'E001')
    expect(within(dialog).getByText('张三')).toBeInTheDocument()
    expect(within(dialog).queryByText('李四')).not.toBeInTheDocument()

    await userEvent.clear(search)
    await userEvent.type(search, '没有这个人')
    expect(within(dialog).getByText('没有匹配的人员')).toBeInTheDocument()
  })

  it('orders the team by 岗位 with the TL of each 岗位 first, and counts the 岗位 in one line', async () => {
    useAuthStore.setState({ permissions: ['project:view', 'allocation:edit'], user: null })
    vi.spyOn(projectApi, 'list').mockResolvedValue({
      success: true,
      data: { items: [{ ...sampleProjects[1], member_count: 4 }], total: 1, page: 1, pageSize: 20 },
    })
    const members = [
      {
        id: 21, employee_id: 1, project_id: 2, status: 'active', join_date: '2026-01-01', allocation_pct: 100,
        created_at: '2026-01-01', updated_at: '2026-01-01',
        employee: { id: 1, name: '张三', employee_no: 'E001', position: '研发工程师' },
      },
      {
        id: 22, employee_id: 2, project_id: 2, status: 'active', is_tl: true, join_date: '2026-01-01', allocation_pct: 100,
        created_at: '2026-01-01', updated_at: '2026-01-01',
        employee: { id: 2, name: '李四', employee_no: 'E002', position: '研发工程师' },
      },
      {
        id: 23, employee_id: 3, project_id: 2, status: 'active', join_date: '2026-01-01', allocation_pct: 100,
        created_at: '2026-01-01', updated_at: '2026-01-01',
        employee: { id: 3, name: '王五', employee_no: 'E003', position: '测试工程师' },
      },
      {
        id: 24, employee_id: 4, project_id: 2, status: 'active', join_date: '2026-01-01', allocation_pct: 100,
        created_at: '2026-01-01', updated_at: '2026-01-01',
        employee: { id: 4, name: '赵六', employee_no: 'E004' },
      },
    ] as ProjectAssignment[]
    vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue({
      success: true,
      data: { items: members, total: 4, page: 1, pageSize: 200 },
    })
    const update = vi.spyOn(allocationApi, 'updateAssignment').mockResolvedValue({ success: true, data: members[0] })
    vi.spyOn(projectApi, 'get').mockResolvedValue({ success: true, data: sampleProjects[1] })
    vi.spyOn(projectApi, 'getStatusLogs').mockResolvedValue({ success: true, data: [] })

    renderWithProviders(<ProjectListPage />)
    const activeRow = (await screen.findByText('进行中项目')).closest('tr') as HTMLElement
    await userEvent.click(within(activeRow).getByText('4'))
    const dialog = await screen.findByRole('dialog')

    // 测试工程师 sorts before 研发工程师 the Chinese way (by pinyin), the TL leads its own 岗位, and a member
    // whose 岗位 is not set comes last instead of first.
    const order = [...dialog.querySelectorAll('tbody tr')]
      .map((row) => ['张三', '李四', '王五', '赵六'].find((name) => row.textContent?.includes(name)))
      .filter(Boolean)
    expect(order).toEqual(['王五', '李四', '张三', '赵六'])

    // the 岗位 travels with the row, and the mark sits next to the name it belongs to
    const liRow = within(dialog).getByText('李四').closest('tr') as HTMLElement
    expect(within(liRow).getByText('TL')).toBeInTheDocument()
    expect(within(liRow).getByText('研发工程师')).toBeInTheDocument()

    // one compact line above the table: how many people each 岗位 holds
    expect(within(dialog).getByText('研发工程师 · 2')).toBeInTheDocument()
    expect(within(dialog).getByText('测试工程师 · 1')).toBeInTheDocument()
    expect(within(dialog).getByText('未设岗位 · 1')).toBeInTheDocument()

    // the mark is a real update, in both directions
    await userEvent.click(within(dialog).getByLabelText('标记为 TL 张三'))
    await waitFor(() => expect(update).toHaveBeenCalledWith(21, { is_tl: true }))
    await userEvent.click(within(dialog).getByLabelText('取消 TL 李四'))
    await waitFor(() => expect(update).toHaveBeenCalledWith(22, { is_tl: false }))
  })

  describe('quick assign from the free-resource match', () => {
    const open = async (current: ProjectAssignment[] = []) => {
      useAuthStore.setState({ permissions: ['project:view', 'allocation:edit'], user: null })
      vi.spyOn(projectApi, 'list').mockResolvedValue({
        success: true,
        data: { items: [{ ...sampleProjects[1], member_count: 0 }], total: 1, page: 1, pageSize: 20 },
      })
      vi.spyOn(projectApi, 'get').mockResolvedValue({ success: true, data: { ...sampleProjects[1], member_count: 0 } })
      vi.spyOn(projectApi, 'getStatusLogs').mockResolvedValue({ success: true, data: [] })
      vi.spyOn(allocationApi, 'listAssignments').mockImplementation(async (params) =>
        ({ success: true, data: params?.employee_id ? { items: current, total: current.length, page: 1, pageSize: 100 } : { items: [], total: 0, page: 1, pageSize: 100 } }) as never)
      vi.spyOn(projectApi, 'options').mockResolvedValue({
        success: true,
        data: [
          { id: 2, name: '进行中项目', status: 'active', client_id: 1, client_name: '测试客户' },
          { id: 5, name: '乙项目', status: 'active', client_id: 1, client_name: '测试客户' },
        ],
      })
      vi.spyOn(allocationApi, 'getMonthlyAllocations').mockResolvedValue({
        success: true,
        data: [{ employee_id: 1, employee_name: '张三', month: '2026-11-01', total_pct: 60, is_valid: false, projects: [] }],
      })
      vi.spyOn(employeeApi, 'list').mockResolvedValue({
        success: true,
        data: { items: [{ id: 1, name: '张三', employee_no: 'E001', status: 'active' }], total: 1, page: 1, pageSize: 200 },
      } as never)
      renderWithProviders(<ProjectListPage />)
      const row = (await screen.findByText('进行中项目')).closest('tr') as HTMLElement
      await userEvent.click(within(row).getByText('0'))
      await userEvent.click(await screen.findByRole('button', { name: '内部空闲资源匹配' }))
      const match = (await screen.findAllByRole('dialog')).find((d) => within(d).queryByText('张三'))!
      return within(match)
    }

    it('labels every column and the tech-stack filter, with no raw translation key left on screen', async () => {
      const dialog = await open()
      for (const name of ['姓名', '岗位', '技术栈', '投入占比', '操作']) {
        expect(dialog.getByRole('columnheader', { name })).toBeInTheDocument()
      }
      expect(dialog.getByPlaceholderText('技术栈')).toBeInTheDocument()
      expect(dialog.queryByText(/employee\.column\./)).not.toBeInTheDocument()
    })

    it('puts the person on the project for what they have free, and refreshes the employee screens too', async () => {
      const create = vi.spyOn(allocationApi, 'createAssignment').mockResolvedValue({ success: true, data: {} } as never)
      const dialog = await open()
      const employeesRefetched = vi.spyOn(employeeApi, 'list')
      const before = employeesRefetched.mock.calls.length
      await userEvent.click(dialog.getByRole('button', { name: '加入项目' }))
      // the join dialog opens with this project already chosen; the person has no other project, so it is 100%
      const join = await screen.findByRole('dialog', { name: '加入项目' })
      expect(within(join).getByRole('combobox', { name: /项目/ })).toHaveValue('进行中项目')
      await userEvent.click(within(join).getByRole('button', { name: '确认' }))
      await vi.waitFor(() => expect(create).toHaveBeenCalled())
      expect(create.mock.calls[0][0]).toMatchObject({ employee_id: 1, project_id: 2, allocation_pct: 100 })
      await vi.waitFor(() => expect(employeesRefetched.mock.calls.length).toBeGreaterThan(before))
    })

    // Regression: quick assign used to send the free share without a split, which the server always refuses
    // for someone who is already on another project over the same days.
    it('splits the time with the project the person is already on, so the server accepts it', async () => {
      const create = vi.spyOn(allocationApi, 'createAssignment').mockResolvedValue({ success: true, data: {} } as never)
      const dialog = await open([{ id: 70, employee_id: 1, project_id: 5, status: 'active', join_date: '2026-01-01', allocation_pct: 100, project: { id: 5, name: '乙项目' } } as ProjectAssignment])
      await userEvent.click(dialog.getByRole('button', { name: '加入项目' }))
      const join = await screen.findByRole('dialog', { name: '加入项目' })
      const confirm = within(join).getByRole('button', { name: '确认' })
      await vi.waitFor(() => expect(confirm).toBeEnabled())
      await userEvent.click(confirm)
      await vi.waitFor(() => expect(create).toHaveBeenCalled())
      expect(create.mock.calls[0][0]).toMatchObject({ employee_id: 1, project_id: 2, allocation_pct: 50, rebalance: [{ assignment_id: 70, allocation_pct: 50 }] })
    })

    it('names the ended assignment the new period clashes with', async () => {
      const clash = { response: { data: { error: { details: { reason: 'overlaps_ended_assignment', project: '乙项目', join_date: '2026-01-01', end_date: '2026-06-30' } } } } }
      vi.spyOn(allocationApi, 'createAssignment').mockRejectedValue(clash)
      const dialog = await open()
      await userEvent.click(dialog.getByRole('button', { name: '加入项目' }))
      const join = await screen.findByRole('dialog', { name: '加入项目' })
      await userEvent.click(within(join).getByRole('button', { name: '确认' }))
      expect(await screen.findByText(/乙项目/)).toBeInTheDocument()
    })
  })

  it('displays project BU in the table and detail drawer and filters projects by BU', async () => {
    vi.spyOn(projectApi, 'get').mockResolvedValue({ success: true, data: sampleProjects[1] })
    vi.spyOn(projectApi, 'getStatusLogs').mockResolvedValue({ success: true, data: [] })

    renderWithProviders(<ProjectListPage />)
    const activeRow = (await screen.findByText('进行中项目')).closest('tr') as HTMLElement
    expect(within(activeRow).getByText('BU1')).toBeInTheDocument()

    // Filter by BU1
    await choose(controlOf(document.body, '所属BU'), 'BU1')
    expect(projectApi.list).toHaveBeenLastCalledWith(expect.objectContaining({ bu_id: 10 }))

    // Open detail drawer and verify BU field
    await userEvent.click(screen.getByText('进行中项目'))
    const drawer = await screen.findByRole('dialog')
    expect(within(drawer).getByText('所属BU')).toBeInTheDocument()
    expect(within(drawer).getByText('BU1')).toBeInTheDocument()
  })

  it('keeps the BU a project already has when the owner is changed, instead of inferring it again', async () => {
    vi.spyOn(projectApi, 'list').mockResolvedValue({
      success: true,
      data: {
        items: [
          {
            id: 2, client_id: 1, name: '进行中项目', status: 'active',
            owner: { id: 1, name: '一队负责人', employee_no: 'E001' },
            bu: { id: 10, name: 'BU1' },
            created_at: '2026-01-01', updated_at: '2026-01-01',
          },
        ],
        total: 1, page: 1, pageSize: 20,
      },
    })
    vi.spyOn(departmentApi, 'tree').mockResolvedValue({
      success: true,
      data: {
        departments: [
          { id: 10, name: 'BU1', order_index: 1, member_count: 5, children: [{ id: 101, name: '研发一组', parent_id: 10, order_index: 1, member_count: 3, children: [], created_at: '2026-01-01', updated_at: '2026-01-01' }], created_at: '2026-01-01', updated_at: '2026-01-01' },
          { id: 20, name: 'BU2', order_index: 2, member_count: 4, children: [{ id: 201, name: '交付二组', parent_id: 20, order_index: 1, member_count: 2, children: [], created_at: '2026-01-01', updated_at: '2026-01-01' }], created_at: '2026-01-01', updated_at: '2026-01-01' },
        ],
      },
    })
    vi.spyOn(employeeApi, 'options').mockResolvedValue({
      success: true,
      data: [
        { id: 1, employee_no: 'E001', name: '一队负责人', status: 'active', department_name: '研发一组', department_ids: [101], position: '总监' },
        { id: 2, employee_no: 'E002', name: '二队负责人', status: 'active', department_name: '交付二组', department_ids: [201], position: '总监' },
      ],
    })
    const update = vi.spyOn(projectApi, 'update').mockResolvedValue({ success: true, data: {} as Project })

    renderWithProviders(<ProjectListPage />)
    const row = (await screen.findByText('进行中项目')).closest('tr') as HTMLElement
    await userEvent.click(within(row).getByTitle('编辑'))
    const dialog = await screen.findByRole('dialog', { name: '编辑项目' })
    expect(selectBox(controlOf(dialog, '所属BU'))).toHaveTextContent('BU1')

    await choose(within(dialog).getByLabelText('内部负责人'), /二队负责人/)
    expect(selectBox(controlOf(dialog, '所属BU'))).toHaveTextContent('BU1')

    await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))
    expect(update).toHaveBeenCalledWith(2, expect.objectContaining({ owner_id: 2, bu_id: 10 }))
  })

  it('infers BU from multi-BU owner and PM intersection, shows candidate BU chips, and submits selected bu_id', async () => {
    vi.spyOn(departmentApi, 'tree').mockResolvedValue({
      success: true,
      data: {
        departments: [
          {
            id: 10,
            name: 'BU1',
            order_index: 1,
            member_count: 5,
            children: [{ id: 101, name: '研发一组', parent_id: 10, order_index: 1, member_count: 3, children: [], created_at: '2026-01-01', updated_at: '2026-01-01' }],
            created_at: '2026-01-01',
            updated_at: '2026-01-01',
          },
          {
            id: 20,
            name: 'BU2',
            order_index: 2,
            member_count: 4,
            children: [{ id: 201, name: '交付二组', parent_id: 20, order_index: 1, member_count: 2, children: [], created_at: '2026-01-01', updated_at: '2026-01-01' }],
            created_at: '2026-01-01',
            updated_at: '2026-01-01',
          },
        ],
      },
    })
    vi.spyOn(employeeApi, 'options').mockResolvedValue({
      success: true,
      data: [
        { id: 1, employee_no: 'E001', name: '跨BU负责人', status: 'active', department_name: '一队', department_ids: [101, 201], position: '总监' },
        { id: 2, employee_no: 'E002', name: '二部PM', status: 'active', department_name: '二队', department_ids: [201], position: 'PM' },
      ],
    })
    const create = vi.spyOn(projectApi, 'create').mockResolvedValue({ success: true, data: sampleProjects[0] })

    renderWithProviders(<ProjectListPage />)
    await screen.findByText('待启动项目')

    await userEvent.click(screen.getByRole('button', { name: '新建项目' }))
    const dialog = await screen.findByRole('dialog', { name: '新建项目' })

    await userEvent.type(within(dialog).getByLabelText(/项目名称/), '跨BU归属测试项目')
    await choose(controlOf(dialog, '客户'), '测试客户')

    // Select multi-BU owner -> defaults to primary BU (BU1) and shows candidate BU chips
    await choose(within(dialog).getByLabelText('内部负责人'), /跨BU负责人/)
    expect(within(dialog).getByText(/负责人横跨多个 BU/)).toBeInTheDocument()
    expect(selectBox(controlOf(dialog, '所属BU'))).toHaveTextContent('BU1')

    // Select PM in BU2 -> intersection with owner's BUs (BU1, BU2) automatically switches BU to BU2
    await choose(within(dialog).getByLabelText('项目经理'), /二部PM/)
    expect(selectBox(controlOf(dialog, '所属BU'))).toHaveTextContent('BU2')

    // Click candidate chip BU1 -> switches to BU1 and locks manual selection
    const bu1Chip = within(dialog).getAllByText('BU1').find((el) => el.closest('.ant-tag'))!.closest('.ant-tag') as HTMLElement
    await userEvent.click(bu1Chip)
    expect(selectBox(controlOf(dialog, '所属BU'))).toHaveTextContent('BU1')

    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    expect(create).toHaveBeenCalledWith(expect.objectContaining({
      name: '跨BU归属测试项目',
      owner_id: 1,
      project_manager_id: 2,
      bu_id: 10,
    }))
  })
})

