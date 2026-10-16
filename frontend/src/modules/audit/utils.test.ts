import { describe, expect, it } from 'vitest'
import { EMPTY_FILTERS, buildFilter, formatAuditTime, isValidIP, keyPart, outcomeColor, toLocalInput, type AuditFilterState } from './utils'

const NOW = new Date('2026-10-16T08:00:00Z')
const state = (patch: Partial<AuditFilterState> = {}): AuditFilterState => ({ ...EMPTY_FILTERS, ...patch })

describe('buildFilter', () => {
  it('asks for the last 7 days by default and nothing else', () => {
    const { filter } = buildFilter(state(), NOW)
    expect(filter).toEqual({ from: '2026-10-09T08:00:00.000Z', to: '2026-10-16T08:00:00.000Z' })
  })

  it.each([
    ['24h', '2026-10-15T08:00:00.000Z'],
    ['30d', '2026-09-16T08:00:00.000Z'],
    ['90d', '2026-07-18T08:00:00.000Z'],
  ] as const)('a %s range ends now and starts that long before', (range, from) => {
    expect(buildFilter(state({ range }), NOW).filter).toEqual({ from, to: '2026-10-16T08:00:00.000Z' })
  })

  it('sends every filter that is set, trimmed, and leaves out the empty ones', () => {
    const { filter } = buildFilter(state({ user: '  张三 ', category: 'auth', action: 'login', resource: 'users', outcome: 'denied', ip: ' 10.0.0.5 ', q: ' /api/x ' }), NOW)
    expect(filter).toMatchObject({ user: '张三', category: 'auth', action: 'login', resource: 'users', outcome: 'denied', ip: '10.0.0.5', q: '/api/x' })
    expect(Object.keys(buildFilter(state({ user: '   ' }), NOW).filter!).sort()).toEqual(['from', 'to'])
  })

  it('takes a custom range as typed, in the browser time zone', () => {
    const { filter } = buildFilter(state({ range: 'custom', from: '2026-10-01T09:00', to: '2026-10-02T10:30' }), NOW)
    expect(filter!.from).toBe(new Date('2026-10-01T09:00').toISOString())
    expect(filter!.to).toBe(new Date('2026-10-02T10:30').toISOString())
  })

  it('refuses a custom range that is incomplete, reversed or longer than the 92 days the server accepts', () => {
    expect(buildFilter(state({ range: 'custom', from: '2026-10-01T09:00' }), NOW).problem).toBe('rangeIncomplete')
    expect(buildFilter(state({ range: 'custom', from: '2026-10-02T09:00', to: '2026-10-01T09:00' }), NOW).problem).toBe('rangeOrder')
    expect(buildFilter(state({ range: 'custom', from: '2026-01-01T00:00', to: '2026-10-01T00:00' }), NOW).problem).toBe('rangeTooLong')
    expect(buildFilter(state({ range: 'custom', from: '2026-07-01T00:00', to: '2026-09-30T00:00' }), NOW).problem).toBeUndefined() // 91 days
  })

  it('refuses a half-typed IP address instead of showing an unfiltered list', () => {
    expect(buildFilter(state({ ip: '10.0.' }), NOW).problem).toBe('ip')
    expect(buildFilter(state({ ip: '10.0.0.5' }), NOW).problem).toBeUndefined()
  })
})

describe('isValidIP', () => {
  it('accepts IPv4 and IPv6 and refuses what is not an address', () => {
    for (const ok of ['10.0.0.5', '255.255.255.255', '::1', '2001:db8::ff00:42:8329']) expect(isValidIP(ok), ok).toBe(true)
    for (const bad of ['', '10.0.0', '10.0.0.256', '1.2.3.4.5', 'abc', 'localhost', '10.0.0.5/24']) expect(isValidIP(bad), bad).toBe(false)
  })
})

describe('keyPart', () => {
  it('makes a value usable as one part of an i18n key', () => {
    expect(keyPart('audit.purge')).toBe('audit_purge')
    expect(keyPart('candidates/trash')).toBe('candidates_trash')
    expect(keyPart('base-cities')).toBe('base-cities')
  })
})

describe('formatAuditTime', () => {
  it('shows the second, and a dash for nothing or garbage', () => {
    expect(formatAuditTime('2026-10-16T08:30:15Z')).toMatch(/^2026-10-16 \d{2}:\d{2}:15$/)
    expect(formatAuditTime(null)).toBe('-')
    expect(formatAuditTime('soon')).toBe('-')
  })
})

describe('toLocalInput / outcomeColor', () => {
  it('gives the shape a datetime-local input takes', () => {
    expect(toLocalInput(new Date(2026, 9, 16, 9, 5))).toBe('2026-10-16T09:05')
  })
  it('colours a refusal and an error as problems and a failure as a warning', () => {
    expect([outcomeColor('success'), outcomeColor('failure'), outcomeColor('denied'), outcomeColor('error')]).toEqual(['success', 'warning', 'error', 'error'])
  })
})
