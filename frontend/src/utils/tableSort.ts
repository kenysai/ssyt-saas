import type { GridSortModel } from '@mui/x-data-grid'

export type SortOrder = 'asc' | 'desc'

// The sort parameters of a server-sorted list: the first sorted column, if any. A list without a sorted column
// sends neither, so the server keeps its own default order.
export function sortParams(model: GridSortModel): { sort?: string; order?: SortOrder } {
  const first = model[0]
  if (!first?.sort) return {}
  return { sort: first.field, order: first.sort }
}
