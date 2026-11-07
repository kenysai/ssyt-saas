import { describe, expect, it } from 'vitest'
import { DEFAULT_PAGE_SIZE, PAGE_SIZE_OPTIONS } from './pageSize'

describe('page size', () => {
  it('offers 20, 50 and 100 rows a page', () => {
    expect(PAGE_SIZE_OPTIONS).toEqual([20, 50, 100])
  })

  it('never offers a page above the MIT grid limit', () => {
    // Above 100 the MIT DataGrid throws `MUI X: pageSize cannot exceed 100`.
    expect(Math.max(...PAGE_SIZE_OPTIONS)).toBeLessThanOrEqual(100)
  })

  it('starts on 20 rows a page', () => {
    expect(DEFAULT_PAGE_SIZE).toBe(20)
    expect(PAGE_SIZE_OPTIONS).toContain(DEFAULT_PAGE_SIZE)
  })
})
