import { describe, expect, it } from 'vitest'
import { parseAllocationState } from './allocationState'

describe('parseAllocationState', () => {
  it('takes the three states', () => {
    expect(parseAllocationState('over')).toBe('over')
    expect(parseAllocationState('idle')).toBe('idle')
    expect(parseAllocationState('under')).toBe('under')
  })

  it('takes anything else, or nothing, for no filter', () => {
    expect(parseAllocationState(null)).toBe('')
    expect(parseAllocationState('')).toBe('')
    expect(parseAllocationState('ok')).toBe('')
    expect(parseAllocationState('OVER')).toBe('')
  })
})
