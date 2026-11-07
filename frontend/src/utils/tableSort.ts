export type SortOrder = 'asc' | 'desc'

// The sort parameters of a server-sorted list: the first sorted column, if any. A list without a sorted column
// sends neither, so the server keeps its own default order. Accepts both shapes in use: the DataGrid's
// `{ field, sort }` and the antd table wrapper's `{ field, order }`.
export type SortItem = { field: string; sort?: SortOrder | null; order?: SortOrder }

export function sortParams(model: readonly SortItem[]): { sort?: string; order?: SortOrder } {
  const first = model[0]
  const order = first?.sort ?? first?.order
  if (!first || !order) return {}
  return { sort: first.field, order }
}
