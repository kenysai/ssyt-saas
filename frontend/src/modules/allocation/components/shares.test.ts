import { describe, expect, it } from 'vitest'
import { evenSplit, sharesTotal, sharesValid } from './shares'

const rows = (...pcts: number[]) => pcts.map((pct, i) => ({ key: i, label: `p${i}`, pct }))

describe('evenSplit', () => {
  it('splits evenly', () => {
    expect(evenSplit(2)).toEqual([50, 50])
    expect(evenSplit(4)).toEqual([25, 25, 25, 25])
  })
  it('gives the remainder to the first rows', () => {
    expect(evenSplit(3)).toEqual([34, 33, 33])
    expect(evenSplit(7).reduce((a, b) => a + b, 0)).toBe(100)
  })
  it('returns empty for n <= 0', () => {
    expect(evenSplit(0)).toEqual([])
  })
})

describe('sharesTotal / sharesValid', () => {
  it('sums percentages', () => {
    expect(sharesTotal(rows(30, 70))).toBe(100)
  })
  it('is valid only when total is 100', () => {
    expect(sharesValid(rows(50, 50))).toBe(true)
    expect(sharesValid(rows(50, 40))).toBe(false)
    expect(sharesValid(rows(60, 50))).toBe(false)
  })
  it('rejects zero, non-integer or out of range rows', () => {
    expect(sharesValid(rows(100, 0))).toBe(false)
    expect(sharesValid(rows(50.5, 49.5))).toBe(false)
    expect(sharesValid(rows(101, -1))).toBe(false)
  })
})
