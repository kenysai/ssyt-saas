import { describe, expect, it } from 'vitest'
import { allocationStateOf, parseAllocationState } from './allocationState'

describe('allocationStateOf', () => {
  it.each([
    [0, 'idle'],
    [1, 'under'],
    [99.5, 'under'],
    [100, 'ok'],
    [100.5, 'over'],
    [200, 'over'],
  ])('puts a total of %s in %s', (total, state) => {
    expect(allocationStateOf(total)).toBe(state)
  })
})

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
