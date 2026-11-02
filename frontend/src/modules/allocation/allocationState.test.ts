import { describe, expect, it } from 'vitest'
import { allocationStateOf, isHeldOn, parseAllocationState } from './allocationState'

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

describe('isHeldOn', () => {
  it.each([
    ['2024-01-01', true],
    ['2026-11-02', true],
    ['2027-04-01', false], // joins later: nothing to work on yet
    ['2026-11-02T09:00:00', true],
    ['', true],
  ])('counts a join date of %s against today 2026-11-02: %s', (joinDate, held) => {
    expect(isHeldOn(joinDate, '2026-11-02')).toBe(held)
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
