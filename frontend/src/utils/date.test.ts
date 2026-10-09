import { describe, expect, it } from 'vitest'
import { dateOnly, localDateTimeToISO } from './date'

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
