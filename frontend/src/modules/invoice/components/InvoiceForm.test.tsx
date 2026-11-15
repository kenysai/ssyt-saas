import { afterEach, expect, it, vi } from 'vitest'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { renderWithProviders } from '@/test/render'
import { useAuthStore } from '@/store/authStore'
import { invoiceApi, type InvoiceSeller } from '../api'
import { projectApi } from '@/modules/project/api'
import { allocationApi } from '@/modules/allocation/api'
import { InvoiceForm } from './InvoiceForm'

const seller: InvoiceSeller = {
  id: 3, name: 'Floating Cube Studios', address: 'Hanoi', phone: '', fax: '', vat_number: '', bank_name: '',
  bank_address: '', bank_account: '', account_name: '', swift_code: '', invoice_suffix: 'SH', is_default: true,
}

// A project invoiced to its own entity: the form must use it and not let it be retyped here.
const project = {
  id: 5, client_id: 1, name: 'Epos VN', code: 'EP-1', status: 'active' as const,
  created_at: '2026-01-01', updated_at: '2026-01-01', contract_amount: 100,
  client: { id: 1, name: 'Acme', status: 'active', created_at: '2026-01-01', updated_at: '2026-01-01' },
  invoice_party: { id: 7, name: 'ACME Saigon', address: '1 Road', note: '', use_count: 1 },
}

afterEach(() => {
  vi.restoreAllMocks()
  useAuthStore.setState({ permissions: [], user: null })
})

it('makes the invoice out to the project\'s entity, locks it, and sends the project with it', async () => {
  useAuthStore.setState({ permissions: ['invoice:create'], user: null })
  vi.spyOn(invoiceApi, 'listSellers').mockResolvedValue({ success: true, data: [seller] })
  vi.spyOn(invoiceApi, 'listParties').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(projectApi, 'list').mockResolvedValue({
    success: true, data: { items: [project], total: 1, page: 1, pageSize: 200 },
  })
  vi.spyOn(allocationApi, 'listAssignments').mockResolvedValue({
    success: true, data: { items: [], total: 0, page: 1, pageSize: 100 },
  })
  const create = vi.spyOn(invoiceApi, 'create').mockResolvedValue({
    success: true,
    data: {
      id: 1, invoice_no: '2026080701SH', invoice_date: '2026-08-07', currency: 'USD', bill_to_name: 'ACME Saigon',
      subtotal: 100, tax_amount: 0, shipping: 0, total: 100, status: 'issued', created_by: 'u', void_reason: null,
      created_by_name: 'U', created_at: '2026-08-07T10:00:00', project_id: 5, project_name: 'Epos VN', party_id: 7,
    },
  })
  vi.spyOn(invoiceApi, 'pdf').mockResolvedValue(new Blob())
  window.URL.createObjectURL = vi.fn(() => 'blob:invoice')
  window.URL.revokeObjectURL = vi.fn()

  // The project page hands the project over in the URL, which opens the import dialog on the project.
  renderWithProviders(<InvoiceForm />, { route: '/invoices?project_id=5' })

  const dialog = await screen.findByRole('dialog', { name: '从项目与人员分配导入开票明细' })
  await userEvent.click(within(dialog).getByRole('button', { name: '仅带入客户抬头信息' }))
  await userEvent.hover(await screen.findByTestId('info-hint'))
  await waitFor(() => expect(screen.getByText(/取自项目「Epos VN」/)).toBeInTheDocument())
  // The dialog may already be gone by the time the click returns, so wait for the absence rather than for a removal
  // that has happened: waitForElementToBeRemoved throws when there is nothing left to remove.
  await waitFor(() => expect(screen.queryByRole('dialog', { name: '从项目与人员分配导入开票明细' })).toBeNull())

  // the Bill To is the entity, and it is read-only: it is one text, shared by every project invoicing to it
  const billName = screen.getByDisplayValue('ACME Saigon') as HTMLInputElement
  expect(billName.value).toBe('ACME Saigon')
  expect(billName).toBeDisabled()
  expect((screen.getByDisplayValue('1 Road') as HTMLTextAreaElement).readOnly).toBe(true)

  await userEvent.click(screen.getByRole('button', { name: '生成发票' }))
  await waitFor(() => expect(create).toHaveBeenCalled())
  expect(create.mock.calls[0][0]).toMatchObject({ project_id: 5, bill_to: { name: 'ACME Saigon', address: '1 Road' } })

  // closing the issued dialog resets the project so the next invoice starts clean and unlocked
  const issuedDialog = await screen.findByRole('dialog', { name: '发票已生成' })
  await userEvent.click(within(issuedDialog).getByRole('button', { name: '关闭' }))
  await waitFor(() => expect(screen.queryByRole('dialog', { name: '发票已生成' })).toBeNull())
  expect(screen.queryByTestId('info-hint')).toBeNull()
})

it('preserves the project when copying an invoice that was issued for one', async () => {
  useAuthStore.setState({ permissions: ['invoice:create'], user: null })
  vi.spyOn(invoiceApi, 'listSellers').mockResolvedValue({ success: true, data: [seller] })
  vi.spyOn(invoiceApi, 'listParties').mockResolvedValue({ success: true, data: [] })
  vi.spyOn(projectApi, 'list').mockResolvedValue({
    success: true, data: { items: [project], total: 1, page: 1, pageSize: 200 },
  })
  const create = vi.spyOn(invoiceApi, 'create').mockResolvedValue({
    success: true,
    data: {
      id: 2, invoice_no: '2026080702SH', invoice_date: '2026-08-07', currency: 'USD', bill_to_name: 'ACME Saigon',
      subtotal: 100, tax_amount: 0, shipping: 0, total: 100, status: 'issued', created_by: 'u', void_reason: null,
      created_by_name: 'U', created_at: '2026-08-07T10:00:00', project_id: 5, project_name: 'Epos VN', party_id: 7,
    },
  })
  vi.spyOn(invoiceApi, 'pdf').mockResolvedValue(new Blob())

  renderWithProviders(
    <InvoiceForm
      copyFrom={{
        id: 1, invoice_no: '2026080701SH', invoice_date: '2026-08-07', seller_id: 3, currency: 'USD',
        bill_to_name: 'ACME Saigon', subtotal: 100, tax_amount: 0, shipping: 0, total: 100, status: 'void',
        void_reason: 'typo', created_by: 'u', created_by_name: 'U', created_at: '2026-08-07T10:00:00',
        project_id: 5, project_name: 'Epos VN', party_id: 7,
        content: {
          bill_to: { name: 'ACME Saigon', address: '1 Road' }, ship_to: { name: 'ACME Saigon', address: '1 Road' },
          comments: '', salesperson: '', po_number: '', ship_date: '', ship_via: '', fob_point: '', terms: '',
          items: [{ quantity: 1, description: 'Service', unit_price: 100 }], tax_rate: 0,
        },
      }}
    />,
  )

  await userEvent.hover(await screen.findByTestId('info-hint'))
  await waitFor(() => expect(screen.getByText(/取自项目「Epos VN」/)).toBeInTheDocument())
  await userEvent.click(screen.getByRole('button', { name: '生成发票' }))
  await waitFor(() => expect(create).toHaveBeenCalledWith(expect.objectContaining({ project_id: 5 })))
})

// The seller fills itself in from the list, so what is left to ask for is the Bill To: the form says so under the box
// and nothing is sent while it is empty.
it('asks for the Bill To under the field and sends nothing without it', async () => {
  useAuthStore.setState({ permissions: ['invoice:create'], user: null })
  vi.spyOn(invoiceApi, 'listSellers').mockResolvedValue({ success: true, data: [seller] })
  vi.spyOn(invoiceApi, 'listParties').mockResolvedValue({ success: true, data: [] })
  const create = vi.spyOn(invoiceApi, 'create').mockResolvedValue({ success: true, data: {} } as never)

  renderWithProviders(<InvoiceForm />)
  const billTo = await screen.findByRole('combobox', { name: '开票对象 Bill To - 名称' })
  await userEvent.click(screen.getByRole('button', { name: '生成发票' }))

  expect(await screen.findByText('请填写必填字段')).toBeInTheDocument()
  expect(billTo).toHaveValue('')
  expect(create).not.toHaveBeenCalled()
})

// A money box the server would refuse is refused here, in the same words the toast used.
it('says a tax rate is not a number under the box, and sends nothing', async () => {
  useAuthStore.setState({ permissions: ['invoice:create'], user: null })
  vi.spyOn(invoiceApi, 'listSellers').mockResolvedValue({ success: true, data: [seller] })
  vi.spyOn(invoiceApi, 'listParties').mockResolvedValue({ success: true, data: [] })
  const create = vi.spyOn(invoiceApi, 'create').mockResolvedValue({ success: true, data: {} } as never)

  renderWithProviders(<InvoiceForm />)
  await userEvent.type(await screen.findByRole('combobox', { name: '开票对象 Bill To - 名称' }), 'Acme')
  const taxRate = screen.getByLabelText('税率 (%)')
  await userEvent.clear(taxRate)
  await userEvent.type(taxRate, '1.234')
  await userEvent.click(screen.getByRole('button', { name: '生成发票' }))

  expect(await screen.findByText('税率 (%)格式不正确（最多两位小数）')).toBeInTheDocument()
  expect(create).not.toHaveBeenCalled()
})
