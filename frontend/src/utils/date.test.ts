import { describe, expect, it } from 'vitest'
import dayjs from 'dayjs'
import { businessToday, dateOnly, formatDate, formatDateTime, formatMonth, localDateTimeToISO, tenureMonths } from './date'

describe('dateOnly', () => {
  it('cuts the time off a server timestamp', () => {
    expect(dateOnly('2024-02-01T00:00:00Z')).toBe('2024-02-01')
  })
  it('keeps a plain date', () => {
    expect(dateOnly('2024-02-01')).toBe('2024-02-01')
  })
  it('gives an empty string for nothing or garbage, which an empty date input accepts', () => {
    expect(dateOnly(undefined)).toBe('')
    expect(dateOnly(null)).toBe('')
    expect(dateOnly('')).toBe('')
    expect(dateOnly('soon')).toBe('')
  })
})

describe('localDateTimeToISO', () => {
  it('produces RFC 3339 that the backend can parse', () => {
    const out = localDateTimeToISO('2024-05-01T10:30')
    expect(out).toMatch(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/)
    expect(new Date(out!).getTime()).toBe(new Date('2024-05-01T10:30').getTime())
  })
  it('gives undefined for an empty or invalid value', () => {
    expect(localDateTimeToISO('')).toBeUndefined()
    expect(localDateTimeToISO('nope')).toBeUndefined()
  })
})

describe('formatDate', () => {
  it('shows a server timestamp or a plain date as YYYY-MM-DD, whatever the time zone', () => {
    expect(formatDate('2024-02-01T00:00:00Z')).toBe('2024-02-01')
    expect(formatDate('2024-02-01')).toBe('2024-02-01')
    expect(formatDate('2024-02-01T23:59:59.123456Z')).toBe('2024-02-01')
  })
  it('gives the placeholder, never the raw value, when there is nothing readable', () => {
    expect(formatDate(undefined)).toBe('-')
    expect(formatDate(null)).toBe('-')
    expect(formatDate('')).toBe('-')
    expect(formatDate('soon')).toBe('-')
    expect(formatDate(null, '')).toBe('')
  })
})

describe('formatDateTime', () => {
  it('shows an instant as YYYY-MM-DD HH:mm in local time', () => {
    expect(formatDateTime('2024-02-01T08:30:12')).toBe('2024-02-01 08:30') // no zone: read as local time
    const utc = '2024-02-01T08:30:12.123456Z'
    expect(formatDateTime(utc)).toBe(dayjs(utc).format('YYYY-MM-DD HH:mm'))
  })
  it('gives the placeholder for nothing or garbage', () => {
    expect(formatDateTime(undefined)).toBe('-')
    expect(formatDateTime('')).toBe('-')
    expect(formatDateTime('not a time')).toBe('-')
  })
})

describe('formatMonth', () => {
  it('cuts a month out of a month or a date', () => {
    expect(formatMonth('2026-08')).toBe('2026-08')
    expect(formatMonth('2026-08-07T00:00:00Z')).toBe('2026-08')
    expect(formatMonth(null)).toBe('-')
    expect(formatMonth('August')).toBe('-')
  })
})

describe('businessToday', () => {
  it('is the day in Shanghai, not the browser\'s day', () => {
    // 2026-11-07 00:30 in Shanghai, still 2026-11-06 in UTC
    expect(businessToday(new Date('2026-11-06T16:30:00Z'))).toBe('2026-11-07')
    // 2026-11-06 23:59 in Shanghai
    expect(businessToday(new Date('2026-11-06T15:59:00Z'))).toBe('2026-11-06')
  })
})

describe('tenureMonths', () => {
  it('counts whole months between two business days', () => {
    expect(tenureMonths('2024-01-01', '2024-01-01')).toBe(0)
    expect(tenureMonths('2024-01-15', '2024-03-14')).toBe(1)
    expect(tenureMonths('2024-01-15', '2024-03-15')).toBe(2)
    expect(tenureMonths('2015-01-01T00:00:00Z', '2020-01-01T00:00:00Z')).toBe(60)
  })
  it('has no answer without both days, or when the end is before the start', () => {
    expect(tenureMonths(undefined, '2024-01-01')).toBeNull()
    expect(tenureMonths('2024-01-01', undefined)).toBeNull()
    expect(tenureMonths('2024-05-01', '2024-04-30')).toBeNull()
    expect(tenureMonths('soon', '2024-04-30')).toBeNull()
  })
})
