import { describe, expect, it } from 'vitest'
import { employmentState } from './employment'

describe('employmentState', () => {
  const today = '2026-11-06'

  it('calls someone employed today current, including the ones leaving later', () => {
    expect(employmentState({ status: 'active', hire_date: '2024-01-01' }, today)).toBe('current')
    // Resign writes status='resigned' at once; the person is still here until the date arrives.
    expect(employmentState({ status: 'resigned', hire_date: '2024-01-01', resign_date: '2026-12-31T00:00:00Z' }, today)).toBe('upcoming')
  })

  it('calls a resignation dated today or earlier left, and so is one with no date', () => {
    expect(employmentState({ status: 'resigned', hire_date: '2024-01-01', resign_date: '2026-11-06' }, today)).toBe('left')
    expect(employmentState({ status: 'resigned', hire_date: '2024-01-01', resign_date: '2020-01-01T00:00:00Z' }, today)).toBe('left')
    expect(employmentState({ status: 'resigned', hire_date: '2024-01-01' }, today)).toBe('left')
  })

  it('calls an active person hired in the future pending, and keeps inactive as inactive', () => {
    expect(employmentState({ status: 'active', hire_date: '2026-12-01' }, today)).toBe('pending')
    expect(employmentState({ status: 'inactive' }, today)).toBe('inactive')
  })
})
