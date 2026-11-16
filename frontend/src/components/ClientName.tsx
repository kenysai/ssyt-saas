import { clientLabel } from './clientLabel'

// The short name on the page, the full name on hover, so a table or a chart stays narrow without hiding
// which client a row is about. A row with no client at all keeps the dash the lists use for emptiness.
export function ClientName({ shortName, name }: { shortName?: string | null; name?: string | null }) {
  const label = clientLabel(shortName, name)
  if (!label) return <>-</>
  const full = name?.trim()
  return <span title={full && full !== label ? full : undefined}>{label}</span>
}
