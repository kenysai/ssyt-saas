import { describe, expect, it } from 'vitest'
import { computeTotals, formatMoney, parseHundredths } from './calc'

describe('parseHundredths', () => {
  it('reads plain numbers with at most two decimals', () => {
    expect(parseHundredths('143980.77')).toBe(14398077)
    expect(parseHundredths('19.99')).toBe(1999)
    expect(parseHundredths('6.5')).toBe(650)
    expect(parseHundredths(' 3 ')).toBe(300)
    expect(parseHundredths('0')).toBe(0)
  })
  it('refuses everything else', () => {
    for (const bad of ['', 'abc', '-1', '1.005', '1,000', '1e3', '.5', '5.']) expect(parseHundredths(bad)).toBeNull()
  })
})

describe('computeTotals', () => {
  it('multiplies quantity by price and adds tax and shipping, rounding halves up', () => {
    const t = computeTotals(
      [
        { quantity: '2.5', unit_price: '19.99' }, // 49.975 -> 49.98
        { quantity: '3', unit_price: '100' },
      ],
      '6.25',
      '12.5',
    )
    expect(t.amounts).toEqual([4998, 30000])
    expect(t.subtotal).toBe(34998)
    expect(t.tax).toBe(2187) // 21.87375
    expect(t.total).toBe(34998 + 2187 + 1250)
  })
  it('matches the template invoice', () => {
    const t = computeTotals([{ quantity: '1', unit_price: '143980.77' }], '0', '0')
    expect(t.total).toBe(14398077)
    expect(t.tax).toBe(0)
  })
  it('leaves an incomplete line out of the sum', () => {
    const t = computeTotals([{ quantity: '1', unit_price: '10' }, { quantity: '', unit_price: '5' }], '0', '')
    expect(t.amounts).toEqual([1000, null])
    expect(t.total).toBe(1000)
  })
  it('does not lose precision on large amounts', () => {
    const t = computeTotals([{ quantity: '1000000', unit_price: '999999.99' }], '100', '0')
    expect(t.subtotal).toBe(1_000_000 * 99_999_999) // cents
    expect(t.tax).toBe(t.subtotal)
  })
})

describe('formatMoney', () => {
  it('prints the currency symbol and thousands separators', () => {
    expect(formatMoney('USD', 14398077)).toBe('US$143,980.77')
    expect(formatMoney('USD', 5)).toBe('US$0.05')
    expect(formatMoney('EUR', 123456)).toBe('€1,234.56')
    expect(formatMoney('XYZ', 100)).toBe('XYZ 1.00')
  })
})
