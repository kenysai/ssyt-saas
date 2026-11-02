// Every list starts on a page of 100: the lists here are internal-tool sized, and 20 rows meant constant paging.
// Tables that render many cells per row (virtualization is off in DataTable) keep the 200 ceiling.
export const DEFAULT_PAGE_SIZE = 100
export const PAGE_SIZE_OPTIONS = [100, 200, 500]
export const HEAVY_PAGE_SIZE_OPTIONS = [100, 200]
