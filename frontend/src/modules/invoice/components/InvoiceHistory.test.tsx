import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { projectApi } from '@/modules/project/api'
import { invoiceApi } from '../api'
import { InvoiceHistory } from './InvoiceHistory'

const project = {
  id: 5, client_id: 1, name: 'Epos VN', code: 'EP-1', status: 'active' as const,
  created_at: '2026-01-01', updated_at: '2026-01-01',
}

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1600)
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(600)
  vi.spyOn(HTMLElement.prototype, 'offsetWidth', 'get').mockReturnValue(1600)
  useAuthStore.setState({ permissions: [], user: null })
  vi.spyOn(invoiceApi, 'list').mockResolvedValue({ success: true, data: { items: [], total: 0, page: 1, page_size: 20 } })
  vi.spyOn(projectApi, 'list').mockResolvedValue({ success: true, data: { items: [project], total: 1, page: 1, pageSize: 200 } })
})

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

it('narrows the history to the invoices of one project', async () => {
  renderWithProviders(<InvoiceHistory />)

  await userEvent.click(screen.getByRole('combobox', { name: '关联项目' }))
  await userEvent.click(await screen.findByRole('option', { name: 'Epos VN' }))

  await waitFor(() => expect(invoiceApi.list).toHaveBeenLastCalledWith(expect.objectContaining({ project_id: 5 })))
})
