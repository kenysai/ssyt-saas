import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { screen, within } from '@testing-library/react'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { invoiceApi, type SavedParty } from '../api'
import { PartyManager } from './PartyManager'

const party = (id: number, name: string, usedByProjects: number, clientName: string): SavedParty => ({
  id, name, address: '', note: '', use_count: 0, last_used_at: null, used_by_projects: usedByProjects, client_name: clientName,
})

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: ['invoice:manage-parties'], user: null })
  vi.spyOn(invoiceApi, 'listParties').mockResolvedValue({
    success: true,
    data: [party(1, 'ACME Saigon', 2, 'Acme'), party(2, 'ACME Hanoi', 0, 'Acme')],
  })
})

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

it('shows the client and the projects using each entity, and refuses to delete a used one', async () => {
  renderWithProviders(<PartyManager />)

  const used = within(await screen.findByText('ACME Saigon').then((el) => el.closest('[role="row"]') as HTMLElement))
  expect(used.getByText('Acme')).toBeInTheDocument() // the client the entity is invoiced for
  expect(used.getByRole('button', { name: '删除' })).toBeDisabled()

  const free = within(screen.getByText('ACME Hanoi').closest('[role="row"]') as HTMLElement)
  expect(free.getByRole('button', { name: '删除' })).toBeEnabled()
})
