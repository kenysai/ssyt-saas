import { CURRENCIES } from './api'

// The invoice form shows totals as the user types; the server works them out again and is the
// one that counts. Both do integer arithmetic on hundredths, rounding halves up, so what the
// form shows is what ends up printed.

// "19.99" -> 1999; null when it is not a plain number with at most two decimals.
export function parseHundredths(text: string): number | null {
  const m = /^(\d+)(?:\.(\d{1,2}))?$/.exec(text.trim())
  if (!m) return null
  return Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0') || '0')
}

function mulDivHalfUp(a: number, b: number, div: number): number {
  return Number((BigInt(a) * BigInt(b) + BigInt(div / 2)) / BigInt(div))
}

export interface LineDraft {
  quantity: string // as typed
  unit_price: string
}

export interface Totals {
  amounts: (number | null)[] // per line in cents; null while the line is incomplete
  subtotal: number
  tax: number
  shipping: number
  total: number
}

export function computeTotals(lines: LineDraft[], taxRate: string, shipping: string): Totals {
  const amounts = lines.map((l) => {
    const qty = parseHundredths(l.quantity)
    const unit = parseHundredths(l.unit_price)
    return qty === null || unit === null ? null : mulDivHalfUp(qty, unit, 100)
  })
  const subtotal = amounts.reduce<number>((n, a) => n + (a ?? 0), 0)
  const rate = parseHundredths(taxRate) ?? 0
  const ship = parseHundredths(shipping) ?? 0
  const tax = mulDivHalfUp(subtotal, rate, 10000)
  return { amounts, subtotal, tax, shipping: ship, total: subtotal + tax + ship }
}

export function formatNumber(cents: number): string {
  const whole = String(Math.trunc(cents / 100)).replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return `${whole}.${String(cents % 100).padStart(2, '0')}`
}

export function formatMoney(currency: string, cents: number): string {
  const symbol = CURRENCIES.find((c) => c.code === currency)?.symbol ?? `${currency} `
  return symbol + formatNumber(cents)
}
