import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { workplaceApi } from '@/modules/workplace/api'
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

  it('says it was created, in Chinese', async () => {
    vi.spyOn(assetApi, 'create').mockResolvedValue({ success: true, data: {} } as never)
    await createAsset()
    expect(await screen.findByText('设备已创建')).toBeInTheDocument()
    expect(screen.queryByText(/OK/)).not.toBeInTheDocument()
  })
})
