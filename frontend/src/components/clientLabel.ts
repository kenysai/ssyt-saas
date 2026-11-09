// A client as the pages name it: the short name when the client has one, its full name otherwise.
export function clientLabel(shortName?: string | null, name?: string | null): string {
  return shortName?.trim() || name?.trim() || ''
}
