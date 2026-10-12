import dayjs from 'dayjs'
import type { InvoiceDetail, SavedParty } from './api'

export interface ItemDraft {
  quantity: string
  description: string
  unit_price: string
}

export const newItem = (): ItemDraft => ({ quantity: '1', description: '', unit_price: '' })

export const initialForm = () => ({
  sellerId: '',
  invoiceDate: dayjs().format('YYYY-MM-DD'),
  suffix: '',
  currency: 'USD',
  billName: '',
  billAddress: '',
  shipSame: true,
  shipName: '',
  shipAddress: '',
  comments: '',
  salesperson: '',
  poNumber: '',
  shipDate: '',
  shipVia: '',
  fobPoint: '',
  terms: '',
  taxRate: '0',
  shipping: '0',
})

export type FormDraft = ReturnType<typeof initialForm>

// The form for a new invoice that starts from an issued one: everything the user would otherwise type
// again is carried over, but not the number (the server assigns it) nor the date (today). The seller
// is kept only if it still exists, otherwise the form falls back to the default one.
export function draftFromInvoice(inv: InvoiceDetail, sellerIds: number[]): { form: FormDraft; items: ItemDraft[] } {
  const c = inv.content
  const shipSame = c.ship_to.name === c.bill_to.name && c.ship_to.address === c.bill_to.address
  const form: FormDraft = {
    ...initialForm(),
    sellerId: inv.seller_id !== null && sellerIds.includes(inv.seller_id) ? String(inv.seller_id) : '',
    suffix: inv.invoice_no.replace(/^\d+/, ''), // the number is the date, a sequence and the suffix
    currency: inv.currency,
    billName: c.bill_to.name,
    billAddress: c.bill_to.address,
    shipSame,
    shipName: shipSame ? '' : c.ship_to.name,
    shipAddress: shipSame ? '' : c.ship_to.address,
    comments: c.comments,
    salesperson: c.salesperson,
    poNumber: c.po_number,
    shipDate: c.ship_date, // kept: the user changes it by hand
    shipVia: c.ship_via,
    fobPoint: c.fob_point,
    terms: c.terms,
    taxRate: String(c.tax_rate),
    shipping: String(inv.shipping),
  }
  const items = c.items.map((it) => ({ quantity: String(it.quantity), description: it.description, unit_price: String(it.unit_price) }))
  return { form, items: items.length > 0 ? items : [newItem()] }
}

const norm = (s: string) => s.trim().toLowerCase()

// The saved customer with this name and address, ignoring case and surrounding spaces (what the server
// treats as the same one).
export function findParty(parties: SavedParty[], name: string, address: string): SavedParty | undefined {
  return parties.find((p) => norm(p.name) === norm(name) && p.address.trim() === address.trim())
}

// Saved customers whose name, address or note contain the typed text, in the order given.
export function filterParties(parties: SavedParty[], text: string): SavedParty[] {
  const q = norm(text)
  if (!q) return parties
  return parties.filter((p) => [p.name, p.address, p.note].some((v) => norm(v).includes(q)))
}
