import { describe, expect, it } from 'vitest'
import {
  addDays, barWidth, DASH, fmtDays, fmtNum, fmtPct, funnelIsEmpty, isDay, monthEnd, monthOf, monthStart, mondayOf, presetOf, presetRange, rangeProblem,
  shiftMonth, signalNumbers, sundayOf, timeBeijing, todayBeijing,
} from './utils'

describe('days are worked out on the text, not on the browser time zone', () => {
  it('knows the day it is in Beijing at an instant', () => {
    // 2026-05-31 16:00 UTC is 2026-06-01 00:00 in Beijing
    expect(todayBeijing(Date.UTC(2026, 4, 31, 16, 0, 0))).toBe('2026-06-01')
    expect(todayBeijing(Date.UTC(2026, 4, 31, 15, 59, 59))).toBe('2026-05-31')
  })

  it('recognises a real calendar day', () => {
    expect(isDay('2026-02-28')).toBe(true)
    expect(isDay('2028-02-29')).toBe(true)
    expect(isDay('2026-02-30')).toBe(false)
    expect(isDay('2026-13-01')).toBe(false)
    expect(isDay('')).toBe(false)
    expect(isDay('2026-2-3')).toBe(false)
  })

  it('adds days across months and years', () => {
    expect(addDays('2026-01-31', 1)).toBe('2026-02-01')
    expect(addDays('2026-01-01', -1)).toBe('2025-12-31')
    expect(addDays('2026-03-01', -1)).toBe('2026-02-28')
  })

  it('takes the Monday of the week, a Sunday belonging to the week before it', () => {
    expect(mondayOf('2026-06-03')).toBe('2026-06-01') // a Wednesday
    expect(mondayOf('2026-06-01')).toBe('2026-06-01') // the Monday itself
    expect(mondayOf('2026-05-31')).toBe('2026-05-25') // a Sunday is the last day of its week
    expect(sundayOf('2026-06-03')).toBe('2026-06-07')
    expect(mondayOf('2026-01-01')).toBe('2025-12-29') // across the year
  })

  it('gives the first and last day of a month, leap years included', () => {
    expect(monthOf('2026-06-17')).toBe('2026-06')
    expect(monthStart('2026-06')).toBe('2026-06-01')
    expect(monthEnd('2026-06')).toBe('2026-06-30')
    expect(monthEnd('2026-02')).toBe('2026-02-28')
    expect(monthEnd('2028-02')).toBe('2028-02-29')
    expect(monthEnd('2026-12')).toBe('2026-12-31')
  })

  it('moves a month back and forward across the year', () => {
    expect(shiftMonth('2026-01', -1)).toBe('2025-12')
    expect(shiftMonth('2026-12', 1)).toBe('2027-01')
    expect(shiftMonth('2026-06', -18)).toBe('2024-12')
  })

  it('shows the time of day in Beijing', () => {
    expect(timeBeijing('2026-06-01T02:30:00Z')).toBe('10:30')
    expect(timeBeijing('2026-06-01T16:05:00Z')).toBe('00:05')
    expect(timeBeijing(null)).toBe(DASH)
    expect(timeBeijing('nonsense')).toBe(DASH)
  })
})

describe('range presets', () => {
  const today = '2026-06-17'
  it('makes the last n days with today as the last', () => {
    expect(presetRange('last7', today)).toEqual({ from: '2026-06-11', to: '2026-06-17' })
    expect(presetRange('last30', today)).toEqual({ from: '2026-05-19', to: '2026-06-17' })
    expect(presetRange('last90', today)).toEqual({ from: '2026-03-20', to: '2026-06-17' })
  })

  it('makes this month up to today and last month whole', () => {
    expect(presetRange('thisMonth', today)).toEqual({ from: '2026-06-01', to: '2026-06-17' })
    expect(presetRange('lastMonth', today)).toEqual({ from: '2026-05-01', to: '2026-05-31' })
    expect(presetRange('lastMonth', '2026-01-10')).toEqual({ from: '2025-12-01', to: '2025-12-31' })
  })

  it('tells which preset a window is, if any', () => {
    expect(presetOf('2026-05-19', '2026-06-17', today)).toBe('last30')
    expect(presetOf('2026-05-20', '2026-06-17', today)).toBeNull()
  })

  it('finds the two problems the server would refuse: an end before the start, and more than 366 days', () => {
    expect(rangeProblem('2026-06-10', '2026-06-01')).toBe('order')
    expect(rangeProblem('2025-01-01', '2026-01-02')).toBe('tooLong') // 367 days
    expect(rangeProblem('2025-01-01', '2026-01-01')).toBeNull() // 366 days
    expect(rangeProblem('2026-06-01', '2026-06-01')).toBeNull()
    expect(rangeProblem('', '2026-06-01')).toBeNull() // an open end is the server's to answer
  })
})

describe('number formats', () => {
  it('shows a rate with one decimal and a rate without a denominator as a dash', () => {
    expect(fmtPct(58.3)).toBe('58.3%')
    expect(fmtPct(0)).toBe('0.0%')
    expect(fmtPct(null)).toBe(DASH)
    expect(fmtPct(undefined)).toBe(DASH)
  })

  it('groups thousands and shows a dash for no number', () => {
    expect(fmtNum(12345)).toBe('12,345')
    expect(fmtNum(0)).toBe('0')
    expect(fmtNum(undefined)).toBe(DASH)
  })

  it('shows days with one decimal, and a stretch nobody went through as a dash', () => {
    expect(fmtDays(21.5)).toBe('21.5')
    expect(fmtDays(3, 4)).toBe('3.0')
    expect(fmtDays(0, 0)).toBe(DASH)
    expect(fmtDays(undefined)).toBe(DASH)
  })

  it('draws a bar against the biggest, never over a whole or under nothing', () => {
    expect(barWidth(5, 10)).toBe(50)
    expect(barWidth(10, 10)).toBe(100)
    expect(barWidth(20, 10)).toBe(100)
    expect(barWidth(0, 10)).toBe(0)
    expect(barWidth(5, 0)).toBe(0)
    expect(barWidth(-3, 10)).toBe(0)
  })

  it('knows a funnel nobody is in', () => {
    expect(funnelIsEmpty([{ count: 0 }, { count: 0 }])).toBe(true)
    expect(funnelIsEmpty([{ count: 0 }, { count: 1 }])).toBe(false)
    expect(funnelIsEmpty(undefined)).toBe(true)
  })

  it('words a signal\'s numbers: rates with a decimal, an intake as a whole number', () => {
    expect(signalNumbers({ code: 'INTERVIEW_PASS_LOW', cur: 30, base: 62.5 })).toEqual({ cur: '30.0', base: '62.5' })
    expect(signalNumbers({ code: 'INTAKE_DROP', cur: 3, base: 12.5 })).toEqual({ cur: '3', base: '12.5' })
  })
})
