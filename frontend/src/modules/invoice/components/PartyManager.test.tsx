import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { clientApi, type Client } from '@/modules/project/api'
import { invoiceApi, type SavedParty } from '../api'
import { PartyManager } from './PartyManager'

const party = (id: number, name: string, usedByProjects: string[], clientName: string, clientId: number | null = 1, inUse = usedByProjects.length > 0): SavedParty => ({
  id, name, address: '', note: '', use_count: 0, last_used_at: null,
  client_id: clientId, client_name: clientName,
  used_by_projects: usedByProjects.length, used_by_project_names: usedByProjects,
  in_use: inUse,
})

const client = (id: number, name: string): Client => ({ id, name, status: 'active' } as Client)

const rowOf = async (name: string) =>
  within((await screen.findByText(name)).closest('tr') as HTMLElement)

// antd keeps the clickable option in the popup and a hidden copy in the combobox's own listbox, so the option is
// taken the way the conventions describe: by the title the popup draws it with.
const pickOption = async (label: string) => {
  const item = await waitFor(() => {
    const node = document.querySelector(`.ant-select-item-option[title="${label}"]`)
    if (!node) throw new Error(`option ${label} not open`)
    return node as HTMLElement
  })
  await userEvent.click(item)
}

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: ['invoice:manage-parties'], user: null })
  vi.spyOn(invoiceApi, 'listParties').mockResolvedValue({
    success: true,
    data: [party(1, 'ACME Saigon', ['Epos VN', 'BOSS'], 'Acme'), party(2, 'ACME Hanoi', [], 'Acme')],
  })
  vi.spyOn(clientApi, 'list').mockResolvedValue({
    success: true,
    data: { items: [client(1, 'Acme'), client(9, 'Globex')], total: 2, page: 1, pageSize: 20 },
  })
})

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

it('shows the client and the projects using each entity, and refuses to delete a used one', async () => {
  renderWithProviders(<PartyManager />)

  const used = await rowOf('ACME Saigon')
  expect(used.getByText('Acme')).toBeInTheDocument() // the client the entity is invoiced for
  expect(used.getByText('Epos VN、BOSS')).toBeInTheDocument() // which projects invoice to it
  expect(used.getByRole('button', { name: '删除' })).toBeDisabled()

  const free = await rowOf('ACME Hanoi')
  expect(free.getByRole('button', { name: '删除' })).toBeEnabled()
})

it('disables deleting an entity that has no projects anymore but is still referenced by an issued invoice', async () => {
  vi.spyOn(invoiceApi, 'listParties').mockResolvedValue({
    success: true,
    data: [party(3, 'Invoiced Once', [], 'Acme', 1, true)],
  })
  renderWithProviders(<PartyManager />)

  const row = await rowOf('Invoiced Once')
  expect(row.getByRole('button', { name: '删除' })).toBeDisabled()
})

// The entity says which client it is invoiced for, so the toolbox can group them; the name and address are untouched.
it('changes the client an entity is invoiced for', async () => {
  const update = vi.spyOn(invoiceApi, 'updateParty').mockResolvedValue({
    success: true, data: party(1, 'ACME Saigon', ['Epos VN', 'BOSS'], 'Globex', 9),
  })
  renderWithProviders(<PartyManager />)

  await userEvent.click((await rowOf('ACME Saigon')).getByRole('button', { name: '编辑' }))
  const dialog = within(await screen.findByRole('dialog'))
  const combobox = dialog.getByRole('combobox')
  expect(combobox).toHaveValue('Acme')

  await userEvent.clear(combobox)
  await userEvent.type(combobox, 'Glo')
  await pickOption('Globex')
  await userEvent.click(dialog.getByRole('button', { name: '保存' }))

  await waitFor(() => expect(update).toHaveBeenCalledWith(1, expect.objectContaining({ client_id: 9 })))
})
