import { describe, expect, it } from 'vitest'
import { sortParams } from './tableSort'

describe('sortParams', () => {
  it('sends nothing when no column is sorted, so the server keeps its default order', () => {
    expect(sortParams([])).toEqual({})
    expect(sortParams([{ field: 'name', sort: null }])).toEqual({})
  })

  it('sends the first sorted column and its direction', () => {
    expect(sortParams([{ field: 'name', sort: 'asc' }])).toEqual({ sort: 'name', order: 'asc' })
    expect(sortParams([{ field: 'hire_date', sort: 'desc' }])).toEqual({ sort: 'hire_date', order: 'desc' })
  })

  it('ignores columns after the first', () => {
    expect(sortParams([
      { field: 'name', sort: 'desc' },
      { field: 'status', sort: 'asc' },
    ])).toEqual({ sort: 'name', order: 'desc' })
  })
})
