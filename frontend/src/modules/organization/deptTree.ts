import type { Department } from './api'

// Where a dragged department ends up: under `parentId` (null = the top level) at position `index` among the
// siblings it will have there (the department itself not counted).
export interface MoveTarget {
  parentId: number | null
  index: number
}

// Dropping on the top quarter of a row puts the department in front of it, on the bottom quarter behind it, anywhere in
// between inside it (as its last sub-department).
export type DropZone = 'before' | 'inside' | 'after'

export function zoneFor(pointerY: number, rowTop: number, rowHeight: number): DropZone {
  const ratio = (pointerY - rowTop) / rowHeight
  if (ratio < 0.25) return 'before'
  if (ratio > 0.75) return 'after'
  return 'inside'
}

function indexTree(tree: Department[]) {
  const byId = new Map<number, Department>()
  const parentOf = new Map<number, number | null>()
  const siblingsOf = new Map<number | null, Department[]>()
  const walk = (list: Department[], parent: number | null) => {
    siblingsOf.set(parent, list)
    for (const d of list) {
      byId.set(d.id, d)
      parentOf.set(d.id, parent)
      walk(d.children ?? [], d.id)
    }
  }
  walk(tree, null)
  return { byId, parentOf, siblingsOf }
}

export function findDepartment(tree: Department[], id: number): Department | undefined {
  return indexTree(tree).byId.get(id)
}

// Every department with its path ("A / B / C"), in tree order, for pickers.
export function flattenWithPath(tree: Department[]): { id: number; name: string; path: string }[] {
  const out: { id: number; name: string; path: string }[] = []
  const walk = (list: Department[], prefix: string) => {
    for (const d of list) {
      const path = prefix ? `${prefix} / ${d.name}` : d.name
      out.push({ id: d.id, name: d.name, path })
      walk(d.children ?? [], path)
    }
  }
  walk(tree, '')
  return out
}

// Every department below `id`.
export function descendantIds(tree: Department[], id: number): Set<number> {
  const out = new Set<number>()
  const start = indexTree(tree).byId.get(id)
  const walk = (d: Department) => d.children?.forEach((c) => { out.add(c.id); walk(c) })
  if (start) walk(start)
  return out
}

// What dropping `activeId` on `overId` in the given zone means, or null when it would change nothing or is not
// allowed (onto itself, or into its own sub-departments, which would cut the tree off from its root).
export function resolveMove(tree: Department[], activeId: number, overId: number, zone: DropZone): MoveTarget | null {
  if (activeId === overId) return null
  const { byId, parentOf, siblingsOf } = indexTree(tree)
  if (!byId.has(activeId) || !byId.has(overId)) return null
  if (descendantIds(tree, activeId).has(overId)) return null

  let parentId: number | null
  let index: number
  if (zone === 'inside') {
    parentId = overId
    index = (siblingsOf.get(overId) ?? []).filter((d) => d.id !== activeId).length
  } else {
    parentId = parentOf.get(overId) ?? null
    const siblings = (siblingsOf.get(parentId) ?? []).filter((d) => d.id !== activeId)
    const at = siblings.findIndex((d) => d.id === overId)
    index = zone === 'before' ? at : at + 1
  }

  const currentParent = parentOf.get(activeId) ?? null
  if (parentId === currentParent && (siblingsOf.get(currentParent) ?? []).findIndex((d) => d.id === activeId) === index) {
    return null // already there
  }
  return { parentId, index }
}

// Does the move change the department's parent (as opposed to only its place among its siblings)?
export function changesParent(tree: Department[], activeId: number, target: MoveTarget): boolean {
  return (indexTree(tree).parentOf.get(activeId) ?? null) !== target.parentId
}

// The people in a department and everything below it, as the tree shows them (someone in two departments of one
// branch is counted in each).
export function subtreeCount(dept: Department): number {
  return (dept.member_count ?? 0) + (dept.children ?? []).reduce((sum, c) => sum + subtreeCount(c), 0)
}
