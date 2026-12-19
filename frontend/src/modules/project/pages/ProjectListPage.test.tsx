import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { employeeApi } from '@/modules/employee/api'
import { departmentApi } from '@/modules/organization/api'
import { useAuthStore } from '@/store/authStore'
import { clientApi, projectApi, type Project } from '../api'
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

  it('displays project BU in the table and filters projects by BU', async () => {
    renderWithProviders(<ProjectListPage />)
    const activeRow = (await screen.findByText('进行中项目')).closest('tr') as HTMLElement
    expect(within(activeRow).getByText('BU1')).toBeInTheDocument()

    await choose(controlOf(document.body, '所属BU'), 'BU1')
    expect(projectApi.list).toHaveBeenLastCalledWith(expect.objectContaining({ bu_id: 10 }))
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

  it('opens on my projects, with every project one choice away', async () => {
    renderWithProviders(<ProjectListPage />)
    await screen.findByText('待启动项目')
    // the list is about the work this person is part of, unless they say otherwise
    expect(projectApi.list).toHaveBeenLastCalledWith(expect.objectContaining({ mine: true }))

    await choose(controlOf(document.body, '范围'), '全部项目')
    expect(projectApi.list).toHaveBeenLastCalledWith(expect.not.objectContaining({ mine: true }))
  })
})
