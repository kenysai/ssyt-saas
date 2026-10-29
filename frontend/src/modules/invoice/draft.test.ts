import { describe, expect, it } from 'vitest'
import type { InvoiceDetail, SavedParty } from './api'
import { draftFromInvoice, filterParties, findParty } from './draft'

const detail = (over: Partial<InvoiceDetail> = {}, content: Partial<InvoiceDetail['content']> = {}): InvoiceDetail => ({
  id: 1, invoice_no: '2026080701SH', invoice_date: '2026-08-07', seller_id: 3, currency: 'EUR', bill_to_name: 'Acme',
  subtotal: 100, tax_amount: 0, shipping: 12.5, total: 112.5, status: 'issued', void_reason: null,
  created_by: 'u', created_by_name: 'U', created_at: '2026-08-07T10:00:00',
  project_id: null, project_name: '', party_id: null,
  content: {
    bill_to: { name: 'Acme', address: 'Hanoi' }, ship_to: { name: 'Acme', address: 'Hanoi' }, comments: 'note',
    salesperson: 'Stephen', po_number: 'PO-9', ship_date: '2026-08-09', ship_via: 'DHL', fob_point: 'HN', terms: 'Net 30',
    items: [{ quantity: 2, description: 'Fees\nJuly 2026', unit_price: 50 }], tax_rate: 10, ...content,
  },
  ...over,
})

describe('draftFromInvoice', () => {
  it('carries everything typed, keeps ship date and P.O., and drops the number and date', () => {
    const { form, items } = draftFromInvoice(detail(), [3])
    expect(form).toMatchObject({
      sellerId: '3', suffix: 'SH', currency: 'EUR', billName: 'Acme', billAddress: 'Hanoi', shipSame: true,
      comments: 'note', salesperson: 'Stephen', poNumber: 'PO-9', shipDate: '2026-08-09', shipVia: 'DHL', fobPoint: 'HN',
      terms: 'Net 30', taxRate: '10', shipping: '12.5',
    })
    expect(form.invoiceDate).not.toBe('2026-08-07') // today, not the copied invoice's date
    expect(items).toEqual([{ quantity: '2', description: 'Fees\nJuly 2026', unit_price: '50' }])
  })

  it('takes a different Ship To as is', () => {
    const { form } = draftFromInvoice(detail({}, { ship_to: { name: 'Acme Warehouse', address: 'Da Nang' } }), [3])
    expect(form).toMatchObject({ shipSame: false, shipName: 'Acme Warehouse', shipAddress: 'Da Nang' })
  })

  it('leaves the seller to the default when it no longer exists or was never recorded', () => {
    expect(draftFromInvoice(detail(), [7]).form.sellerId).toBe('')
    expect(draftFromInvoice(detail({ seller_id: null }), [3]).form.sellerId).toBe('')
  })

  it('reads a longer suffix and still gives one empty row when there are no items', () => {
    const { form, items } = draftFromInvoice(detail({ invoice_no: '202608071ES-1' }, { items: [] }), [3])
    expect(form.suffix).toBe('ES-1')
    expect(items).toHaveLength(1)
  })
})

const party = (id: number, name: string, address: string, note = ''): SavedParty =>
  ({
    id, name, address, note, use_count: 0, last_used_at: null,
    client_id: null, client_name: '', used_by_projects: 0, used_by_project_names: [], in_use: false,
  })

describe('saved customers', () => {
  const list = [party(1, 'CÔNG TY FLOATING CUBE', 'Hanoi\nTax 1'), party(2, 'Acme', 'Saigon', 'Vietnam entity'), party(3, 'Acme', 'Berlin')]

  it('matches name and address ignoring case and spaces, but not another address', () => {
    expect(findParty(list, ' acme ', 'Saigon ')?.id).toBe(2)
    expect(findParty(list, 'Acme', 'Berlin')?.id).toBe(3)
    expect(findParty(list, 'Acme', 'Paris')).toBeUndefined()
  })

  it('filters by name, address or note', () => {
    expect(filterParties(list, 'acme').map((p) => p.id)).toEqual([2, 3])
    expect(filterParties(list, 'vietnam').map((p) => p.id)).toEqual([2])
    expect(filterParties(list, 'tax 1').map((p) => p.id)).toEqual([1])
    expect(filterParties(list, '  ')).toBe(list)
  })
})
