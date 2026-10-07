export interface ShareRow {
  key: number
  label: string
  pct: number
}

// even split of 100 across n rows, remainder going to the first rows (3 -> 34/33/33)
export function evenSplit(n: number): number[] {
  if (n <= 0) return []
  const base = Math.floor(100 / n)
  const rem = 100 - base * n
  return Array.from({ length: n }, (_, i) => base + (i < rem ? 1 : 0))
}

export function sharesTotal(rows: ShareRow[]): number {
  return rows.reduce((sum, r) => sum + r.pct, 0)
}

export function sharesValid(rows: ShareRow[]): boolean {
  return rows.every(r => Number.isInteger(r.pct) && r.pct >= 1 && r.pct <= 100) && sharesTotal(rows) === 100
}
