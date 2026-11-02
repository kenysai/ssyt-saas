import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { clientApi, type Client } from '../api'
import { ClientListPage } from './ClientListPage'

// What axios rejects with for a non-2xx answer: its own English text, and the server's envelope in response.data.
const httpError = (status: number, error: object) =>
  Object.assign(new Error(`Request failed with status code ${status}`), { response: { status, data: { success: false, error } } })

const acme = { id: 1, name: '甲公司', status: 'active' } as Client

// jsdom has no layout; give the grid a size so it renders its rows.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: ['project:view', 'project:create', 'project:edit', 'project:delete'], user: null })
  vi.spyOn(clientApi, 'list').mockResolvedValue({ success: true, data: { items: [acme], total: 1, page: 1, pageSize: 20 } })
})
afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

async function deleteAcme() {
  renderWithProviders(<ClientListPage />)
  const row = (await screen.findByText('甲公司')).closest('[role="row"]') as HTMLElement
  await userEvent.click(within(row).getByTestId('DeleteIcon').closest('button')!)
  await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', { name: '删除' }))
}

describe('ClientListPage: server sorting', () => {
  it('sorts every client on the server and resets to the first page', async () => {
    renderWithProviders(<ClientListPage />)
    await screen.findByText('甲公司')

    const nameHeader = screen.getByRole('columnheader', { name: /名称/ })
    await userEvent.click(nameHeader)
    await waitFor(() => expect(clientApi.list).toHaveBeenLastCalledWith(expect.objectContaining({ sort: 'name', order: 'asc', page: 1 })))

    await userEvent.click(nameHeader)
    await waitFor(() => expect(clientApi.list).toHaveBeenLastCalledWith(expect.objectContaining({ sort: 'name', order: 'desc', page: 1 })))

    // The third click clears the sort, so the server's default order comes back.
    await userEvent.click(nameHeader)
    await waitFor(() => expect(clientApi.list).toHaveBeenLastCalledWith(expect.not.objectContaining({ sort: expect.anything() })))
  })
})

describe('ClientListPage: deleting a client', () => {
  it('says the client still has active projects when the server answers 409', async () => {
    vi.spyOn(clientApi, 'delete').mockRejectedValue(httpError(409, { code: 'CLIENT_HAS_ACTIVE_PROJECTS', message: '客户下还有进行中的项目，不能删除' }))
    await deleteAcme()
    expect(await screen.findByText('客户下还有进行中的项目，不能删除')).toBeInTheDocument()
  })

  it('keeps its own words when the server cannot be reached', async () => {
    vi.spyOn(clientApi, 'delete').mockRejectedValue(new Error('Network Error'))
    await deleteAcme()
    expect(await screen.findByText('客户删除失败')).toBeInTheDocument()
  })
})
