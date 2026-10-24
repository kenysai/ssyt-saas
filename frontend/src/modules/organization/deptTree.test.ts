import { describe, expect, it } from 'vitest'
import type { Department } from './api'
import { changesParent, descendantIds, findDepartment, flattenWithPath, resolveMove, subtreeCount, zoneFor } from './deptTree'

const d = (id: number, name: string, children: Department[] = []): Department =>
  ({ id, name, order_index: 0, created_at: '', updated_at: '', children }) as Department

// A > (A1, A2), B > (B1), C
const tree = [d(1, 'A', [d(2, 'A1'), d(3, 'A2')]), d(4, 'B', [d(5, 'B1')]), d(6, 'C')]

describe('zoneFor', () => {
  it('splits a row into a top quarter, a middle and a bottom quarter', () => {
    expect(zoneFor(100, 100, 40)).toBe('before')
    expect(zoneFor(109, 100, 40)).toBe('before')
    expect(zoneFor(110, 100, 40)).toBe('inside')
    expect(zoneFor(130, 100, 40)).toBe('inside')
    expect(zoneFor(131, 100, 40)).toBe('after')
    expect(zoneFor(140, 100, 40)).toBe('after')
  })
})

describe('resolveMove', () => {
  it('drops inside another department as its last sub-department', () => {
    expect(resolveMove(tree, 2, 4, 'inside')).toEqual({ parentId: 4, index: 1 })
    expect(resolveMove(tree, 2, 6, 'inside')).toEqual({ parentId: 6, index: 0 }) // C has none yet
  })

  it('drops in front of or behind a department, taking its parent', () => {
    expect(resolveMove(tree, 2, 5, 'before')).toEqual({ parentId: 4, index: 0 })
    expect(resolveMove(tree, 2, 5, 'after')).toEqual({ parentId: 4, index: 1 })
    expect(resolveMove(tree, 2, 4, 'before')).toEqual({ parentId: null, index: 1 }) // up to the top level, between A and B
    expect(resolveMove(tree, 1, 6, 'before')).toEqual({ parentId: null, index: 1 }) // A before C: A is not counted
    expect(resolveMove(tree, 1, 6, 'after')).toEqual({ parentId: null, index: 2 })
  })

  it('reorders among its own siblings', () => {
    expect(resolveMove(tree, 2, 3, 'after')).toEqual({ parentId: 1, index: 1 })
    expect(resolveMove(tree, 3, 2, 'before')).toEqual({ parentId: 1, index: 0 })
  })

  it('does nothing when the department would stay where it is', () => {
    expect(resolveMove(tree, 2, 3, 'before')).toBeNull() // A1 is already in front of A2
    expect(resolveMove(tree, 3, 2, 'after')).toBeNull()
    expect(resolveMove(tree, 3, 1, 'inside')).toBeNull() // A2 is already the last one in A
    expect(resolveMove(tree, 2, 2, 'inside')).toBeNull()
  })

  it('refuses to put a department into itself or its own sub-departments', () => {
    expect(resolveMove(tree, 1, 2, 'inside')).toBeNull()
    expect(resolveMove(tree, 1, 3, 'before')).toBeNull()
    expect(resolveMove(tree, 1, 1, 'after')).toBeNull()
  })

  it('ignores departments that are not in the tree', () => {
    expect(resolveMove(tree, 99, 4, 'inside')).toBeNull()
    expect(resolveMove(tree, 2, 99, 'inside')).toBeNull()
  })
})

describe('tree helpers', () => {
  it('lists descendants and finds departments', () => {
    expect([...descendantIds(tree, 1)].sort()).toEqual([2, 3])
    expect(descendantIds(tree, 6).size).toBe(0)
    expect(findDepartment(tree, 5)?.name).toBe('B1')
  })

  it('lists departments with their paths, in tree order', () => {
    expect(flattenWithPath(tree).map((x) => x.path)).toEqual(['A', 'A / A1', 'A / A2', 'B', 'B / B1', 'C'])
  })

  it('tells a change of parent from a change of order', () => {
    expect(changesParent(tree, 2, { parentId: 4, index: 0 })).toBe(true)
    expect(changesParent(tree, 2, { parentId: null, index: 0 })).toBe(true)
    expect(changesParent(tree, 2, { parentId: 1, index: 1 })).toBe(false)
  })
})

describe('subtreeCount', () => {
  const counted = (id: number, members: number | undefined, children: Department[] = []): Department => ({ ...d(id, `D${id}`, children), member_count: members })

  it('adds the people of a department to those of everything below it', () => {
    expect(subtreeCount(counted(1, 2, [counted(2, 3), counted(3, 1, [counted(4, 4)])]))).toBe(10)
  })

  it('counts a department whose tree gave no number as empty', () => {
    expect(subtreeCount(counted(1, undefined, [counted(2, 3)]))).toBe(3)
    expect(subtreeCount(d(1, 'A'))).toBe(0)
  })
})
