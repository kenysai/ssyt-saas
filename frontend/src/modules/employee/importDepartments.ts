// Turns the department cell of an employee import row into department IDs.
// Each entry is a numeric ID, a department name, or a path such as "数字盛世/BU5" (what the WeCom export has).
// Entries are separated by | , ， 、 ; or ；. A name that matches no department, or more than one, is returned
// in `unmatched` so the preview can warn and the user can pick the department there.
export function resolveDepartmentCell(
  raw: string,
  pathById: Record<number, string>,
): { ids: number[]; unmatched: string[] } {
  const entries = Object.entries(pathById).map(([id, path]) => ({ id: Number(id), path }))
  const ids: number[] = []
  const unmatched: string[] = []
  for (const token of raw.split(/[|,，、;；]/).map((s) => s.trim()).filter(Boolean)) {
    if (/^\d+$/.test(token)) {
      if (Number(token) > 0) ids.push(Number(token))
      continue
    }
    const tiers = [
      (path: string) => path === token,
      (path: string) => path.endsWith(`/${token}`),
    ]
    let found: number[] = []
    for (const tier of tiers) {
      found = entries.filter((e) => tier(e.path)).map((e) => e.id)
      if (found.length) break
    }
    if (found.length === 1) ids.push(found[0])
    else unmatched.push(token)
  }
  return { ids: [...new Set(ids)], unmatched }
}
