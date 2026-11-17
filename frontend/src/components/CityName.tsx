import { cityLabel } from './cityLabel'

// The city of a row on the page: the name the 省-市 dictionary gave it in the language of the screen, or the city
// somebody typed as 其他（手填）. An English reader gets the Chinese name in the tooltip - it is what the record was
// written by, and a colleague reads it that way - while the Chinese page has nothing to add (the same reader never
// hovered for the English name). A row with no city at all keeps the dash the lists use for emptiness.
export function CityName({ name, nameEn, text }: { name?: string | null; nameEn?: string | null; text?: string | null }) {
  const label = cityLabel(name, nameEn, text)
  if (!label) return <>-</>
  const chinese = (name?.trim() || text?.trim()) ?? ''
  return <span title={chinese && chinese !== label ? chinese : undefined}>{label}</span>
}
