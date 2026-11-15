import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { workplaceApi } from '@/modules/workplace/api'
import { employeeApi } from '@/modules/employee/api'
import { assetApi } from '../api'
import { AssetListPage } from './AssetListPage'

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

beforeEach(() => {
  useAuthStore.setState({ permissions: ['asset:view', 'asset:create', 'asset:edit'], user: null })
  vi.spyOn(assetApi, 'list').mockResolvedValue({ success: true, data: { items: [], total: 0, page: 1, page_size: 20 } } as never)
  vi.spyOn(assetApi, 'listCategories').mockResolvedValue({ success: true, data: [] } as never)
  vi.spyOn(workplaceApi, 'list').mockResolvedValue({ success: true, data: [{ id: 7, name: '无锡-恒隆' }] } as never)
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

async function createAsset() {
  renderWithProviders(<AssetListPage />)
  await userEvent.click(screen.getByRole('button', { name: '新增设备' }))
  const dialog = await screen.findByRole('dialog')
  await userEvent.type(within(dialog).getByLabelText(/设备名称/), 'MacBook')
  await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
}

describe('AssetListPage: saving an asset', () => {
  it('sends the chosen workplace and the single note of the form', async () => {
    const create = vi.spyOn(assetApi, 'create').mockResolvedValue({ success: true, data: {} } as never)
    renderWithProviders(<AssetListPage />)
    await userEvent.click(screen.getByRole('button', { name: '新增设备' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.type(within(dialog).getByLabelText(/设备名称/), 'MacBook')
    // the field's label names its select; the clickable options are the ones the popup draws, not the listbox's copies
    const workplaceField = within(dialog).getByLabelText('职场').closest('.ant-select') as HTMLElement
    await userEvent.click(within(workplaceField).getByRole('combobox'))
    await userEvent.click(await screen.findByText('无锡-恒隆', { selector: '.ant-select-item-option-content' }))
    await userEvent.type(within(dialog).getByLabelText('备注'), '贴了资产标签')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))
    expect(create).toHaveBeenCalledWith(expect.objectContaining({ workplace_id: 7, notes: '贴了资产标签' }))
    expect(create.mock.calls[0][0]).not.toHaveProperty('inbound_note')
  })

  it('says the asset number is taken when the server answers 409', async () => {
    vi.spyOn(assetApi, 'create').mockRejectedValue(httpError(409, { code: 'ASSET_NO_TAKEN', message: '资产编号已存在' }))
    await createAsset()
    expect(await screen.findByText('资产编号已存在')).toBeInTheDocument()
  })

  it('says so in Chinese when the server cannot be reached', async () => {
    vi.spyOn(assetApi, 'create').mockRejectedValue(new Error('Network Error'))
    await createAsset()
    expect(await screen.findByText('设备创建失败')).toBeInTheDocument()
    expect(screen.queryByText(/failed/)).not.toBeInTheDocument()
  })

  it('asks for the name under the field and sends nothing without it', async () => {
    const create = vi.spyOn(assetApi, 'create').mockResolvedValue({ success: true, data: {} } as never)
    renderWithProviders(<AssetListPage />)
    await userEvent.click(screen.getByRole('button', { name: '新增设备' }))
    const dialog = await screen.findByRole('dialog')
    await userEvent.click(within(dialog).getByRole('button', { name: '创建' }))

    expect(await screen.findByText('请填写设备名称')).toBeInTheDocument()
    expect(create).not.toHaveBeenCalled()
  })

  it('says it was created, in Chinese', async () => {
    vi.spyOn(assetApi, 'create').mockResolvedValue({ success: true, data: {} } as never)
    await createAsset()
    expect(await screen.findByText('设备已创建')).toBeInTheDocument()
    expect(screen.queryByText(/OK/)).not.toBeInTheDocument()
  })
})

// What used to be said in a toast is now said under the picker it is about.
describe('AssetListPage: assigning an asset', () => {
  const asset = {
    id: 11, asset_no: 'AST-001', name: 'MacBook Pro', asset_type: 'laptop', status: 'in_stock',
    serial_number: 'SN1', brand: 'Apple', model: 'M3', unit: '台', notes: null,
    category_id: null, category_name: null, assignee_id: null, assignee_name: null,
    department_id: null, department_name: null, workplace_id: null, workplace_name: null,
    purchase_date: null, purchase_price: null, warranty_expiry: null, purchase_channel: null,
  }

  it('asks for the employee under the picker and sends nothing without one', async () => {
    vi.mocked(assetApi.list).mockResolvedValue({
      success: true, data: { items: [asset], total: 1, page: 1, page_size: 20 },
    } as never)
    const assign = vi.spyOn(assetApi, 'assign').mockResolvedValue({ success: true, data: asset } as never)

    renderWithProviders(<AssetListPage />)
    await userEvent.click(await screen.findByRole('button', { name: '操作 MacBook Pro' }))
    await userEvent.click(await screen.findByRole('menuitem', { name: '分配设备' }))
    const dialog = await screen.findByRole('dialog', { name: '分配设备' })
    await userEvent.click(within(dialog).getByRole('button', { name: '确认' }))

    expect(await screen.findByText('请选择员工')).toBeInTheDocument()
    expect(assign).not.toHaveBeenCalled()
  })

  it('sends the person the picker was pointed at', async () => {
    vi.mocked(assetApi.list).mockResolvedValue({
      success: true, data: { items: [asset], total: 1, page: 1, page_size: 20 },
    } as never)
    vi.spyOn(employeeApi, 'options').mockResolvedValue({
      success: true, data: [{ id: 7, name: '张三', position: '工程师', department_name: '技术部' }],
    } as never)
    const assign = vi.spyOn(assetApi, 'assign').mockResolvedValue({ success: true, data: asset } as never)

    renderWithProviders(<AssetListPage />)
    await userEvent.click(await screen.findByRole('button', { name: '操作 MacBook Pro' }))
    await userEvent.click(await screen.findByRole('menuitem', { name: '分配设备' }))
    const dialog = await screen.findByRole('dialog', { name: '分配设备' })
    // the list is the server's answer to what was typed, so the option arrives a moment after the typing
    await userEvent.type(within(dialog).getByLabelText('搜索员工'), '张')
    await userEvent.click(await screen.findByText('张三 - 工程师 - 技术部', { selector: '.ant-select-item-option-content' }))
    await userEvent.click(within(dialog).getByRole('button', { name: '确认' }))

    await waitFor(() => expect(assign).toHaveBeenCalledWith(11, 7, '', 'assign', undefined))
  })
})
