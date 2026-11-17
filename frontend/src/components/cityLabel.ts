import i18n from 'i18next'

// A city as the pages name it: the name the server composed from the 省-市 dictionary ("浙江 / 杭州" for a city, "香港"
// for a province) when the row has a code, the city that was 其他（手填）otherwise. Both languages arrive on the row
// (`district_name` and `district_name_en`), so the screen picks the one its reader is on instead of the server guessing
// - the dictionary has no English name for a long 自治州, and that part comes back in Chinese inside both.
//
// The language is fixed for the life of the page (see `i18n.ts`: detected at boot, changed only by a reload), so
// reading it here cannot leave a rendered row in the language the reader has left. `text` is the hand-typed city: it
// is written by a person, in whatever language they write, and is the answer only when the dictionary has none (a row
// without a code, or - an older record or a cached answer - a row whose dictionary name did not arrive).
export function cityLabel(name?: string | null, nameEn?: string | null, text?: string | null): string {
  const chinese = name?.trim()
  const english = nameEn?.trim() || chinese
  return (i18n.language?.startsWith('en') ? english : chinese) || text?.trim() || ''
}
