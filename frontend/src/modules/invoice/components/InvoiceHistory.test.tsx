import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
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
  // antd keeps a hidden copy of the option for the combobox's own listbox; the one that takes the click is the popup's.
  await userEvent.click(await screen.findByText('Epos VN', { selector: '.ant-select-item-option-content' }))

  await waitFor(() => expect(invoiceApi.list).toHaveBeenLastCalledWith(expect.objectContaining({ project_id: 5 })))
})

// An invoice issued without a project can be filed under one afterwards; the Bill To it was printed with stays.
it('files an issued invoice under a project from the row action', async () => {
  useAuthStore.setState({ permissions: ['invoice:create'], user: null })
  const issued = {
    id: 3, invoice_no: '2026080701SH', invoice_date: '2026-08-07', currency: 'USD',
    bill_to_name: 'ACME Saigon', subtotal: 100, tax_amount: 0, shipping: 0, total: 100,
    status: 'issued' as const, void_reason: null, created_by: 'u-1', created_by_name: 'Admin',
    created_at: '2026-08-07T00:00:00Z', project_id: null, project_name: '', party_id: null,
  }
  vi.mocked(invoiceApi.list).mockResolvedValue({ success: true, data: { items: [issued], total: 1, page: 1, page_size: 20 } })
  const setProject = vi.spyOn(invoiceApi, 'setProject').mockResolvedValue({ success: true, data: issued })

  renderWithProviders(<InvoiceHistory />)
  await userEvent.click(await screen.findByRole('button', { name: '关联项目' }))

  const dialog = await screen.findByRole('dialog', { name: /关联项目/ })
  await userEvent.click(screen.getByRole('combobox', { name: '项目' }))
  await userEvent.click(await screen.findByText('Epos VN', { selector: '.ant-select-item-option-content' }))
  await userEvent.click(within(dialog).getByRole('button', { name: '保存' }))

  await waitFor(() => expect(setProject).toHaveBeenCalledWith(3, 5))
})
