import { apiClient } from '@/api/client'
import type { ApiResponse } from '@/api/types'

export interface InvoiceSeller {
  id: number
  name: string
  address: string
  phone: string
  fax: string
  vat_number: string
  bank_name: string
  bank_address: string
  bank_account: string
  account_name: string
  swift_code: string
  invoice_suffix: string
  is_default: boolean
}

export type InvoiceSellerInput = Omit<InvoiceSeller, 'id'>

export interface InvoiceParty {
  name: string
  address: string
}

export interface InvoiceLineInput {
  quantity: number
  description: string
  unit_price: number
}

export interface CreateInvoiceRequest {
  seller_id: number
  invoice_date: string
  invoice_suffix?: string
  currency: string
  bill_to: InvoiceParty
  ship_to?: InvoiceParty
  comments?: string
  salesperson?: string
  po_number?: string
  ship_date?: string
  ship_via?: string
  fob_point?: string
  terms?: string
  items: InvoiceLineInput[]
  tax_rate: number
  shipping: number
  save_party?: boolean // keep the Bill To in the saved customers if it is not there yet
  // The project the invoice is issued for: its own invoicing entity then decides the Bill To.
  project_id?: number
  // The saved customer entity to make the invoice out to, when it is not the project's own.
  party_id?: number
}

// A customer entity kept to be picked on later invoices. Not tied to a client: one client can have several.
export interface SavedParty {
  id: number
  name: string
  address: string
  note: string
  use_count: number
  last_used_at: string | null
  // The client the entity is invoiced for, the projects that invoice to it, and whether any project or issued invoice
  // relies on it (read-only, filled by the backend).
  client_id: number | null
  client_name: string
  used_by_projects: number
  used_by_project_names: string[]
  in_use: boolean
}

// ClientID only groups the list: it never changes what the invoices made out to the entity say.
export type SavedPartyInput = Pick<SavedParty, 'name' | 'address' | 'note' | 'client_id'>

export type InvoiceStatus = 'issued' | 'void'

export interface Invoice {
  id: number
  invoice_no: string
  invoice_date: string
  currency: string
  bill_to_name: string
  subtotal: number
  tax_amount: number
  shipping: number
  total: number
  status: InvoiceStatus
  void_reason: string | null
  created_by: string
  created_by_name: string
  created_at: string
  // The project it was issued for (empty when it was not issued from one) and the entity it was made out to.
  project_id: number | null
  project_name: string
  party_id: number | null
}

// What was printed on an invoice, as stored; a copy of an invoice starts from it.
export interface InvoiceContent {
  bill_to: InvoiceParty
  ship_to: InvoiceParty
  comments: string
  salesperson: string
  po_number: string
  ship_date: string
  ship_via: string
  fob_point: string
  terms: string
  items: InvoiceLineInput[]
  tax_rate: number
}

export interface InvoiceDetail extends Invoice {
  seller_id: number | null
  content: InvoiceContent
}

export interface InvoiceListResponse {
  items: Invoice[]
  total: number
  page: number
  page_size: number
}

// What the backend can print an invoice in; the symbol is what is printed before the amount.
export const CURRENCIES = [
  { code: 'USD', symbol: 'US$' },
  { code: 'EUR', symbol: '€' },
  { code: 'CNY', symbol: 'CN¥' },
  { code: 'GBP', symbol: '£' },
  { code: 'HKD', symbol: 'HK$' },
]

export const MAX_INVOICE_ITEMS = 9

export const invoiceApi = {
  listSellers: () => apiClient.get('/api/invoice-sellers') as Promise<ApiResponse<InvoiceSeller[]>>,
  createSeller: (data: InvoiceSellerInput) =>
    apiClient.post('/api/invoice-sellers', data) as Promise<ApiResponse<InvoiceSeller>>,
  updateSeller: (id: number, data: InvoiceSellerInput) =>
    apiClient.put(`/api/invoice-sellers/${id}`, data) as Promise<ApiResponse<InvoiceSeller>>,
  deleteSeller: (id: number) => apiClient.delete(`/api/invoice-sellers/${id}`) as Promise<ApiResponse<null>>,

  listParties: () => apiClient.get('/api/invoice-parties') as Promise<ApiResponse<SavedParty[]>>,
  createParty: (data: SavedPartyInput) => apiClient.post('/api/invoice-parties', data) as Promise<ApiResponse<SavedParty>>,
  updateParty: (id: number, data: SavedPartyInput) =>
    apiClient.put(`/api/invoice-parties/${id}`, data) as Promise<ApiResponse<SavedParty>>,
  deleteParty: (id: number) => apiClient.delete(`/api/invoice-parties/${id}`) as Promise<ApiResponse<null>>,

  get: (id: number) => apiClient.get(`/api/invoices/${id}`) as Promise<ApiResponse<InvoiceDetail>>,
  create: (data: CreateInvoiceRequest) => apiClient.post('/api/invoices', data) as Promise<ApiResponse<Invoice>>,
  list: (params: { page: number; page_size: number; status?: string; keyword?: string; project_id?: number; sort?: string; order?: 'asc' | 'desc' }) =>
    apiClient.get('/api/invoices', { params }) as Promise<ApiResponse<InvoiceListResponse>>,
  void: (id: number, reason: string) =>
    apiClient.post(`/api/invoices/${id}/void`, { reason }) as Promise<ApiResponse<Invoice>>,
  // Files an existing invoice under a project (null: under none). Only the link changes, never the Bill To.
  setProject: (id: number, projectId: number | null) =>
    apiClient.put(`/api/invoices/${id}/project`, { project_id: projectId }) as Promise<ApiResponse<Invoice>>,
  pdf: (id: number) => apiClient.get(`/api/invoices/${id}/pdf`, { responseType: 'blob' }) as Promise<Blob>,
}

// Saves a PDF the user asked for under its invoice number.
export async function downloadInvoicePdf(id: number, invoiceNo: string): Promise<void> {
  const blob = await invoiceApi.pdf(id)
  const url = window.URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${invoiceNo}.pdf`
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  window.URL.revokeObjectURL(url)
}
