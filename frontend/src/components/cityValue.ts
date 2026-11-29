// What the shared 省-市 control holds, in its own file because it is a value and not a component: a screen that sends
// or reads it (a page building a request, a test) does not need the picker to import it.

// 「未填」: the third answer of a filter, next to a district and a typed city. It is not a code, so it cannot collide
// with a division code.
export const CITY_NONE = '__none__'

// 「其他（手填）」: a city outside the dictionary, typed by hand. Not a code either; it exists so the field can tell
// "nothing chosen yet" from "其他 was chosen", and draw the text box only for the latter.
export const CITY_OTHER = '__other__'

// What the field holds. `text` means something only while `code` is null; a code is the stronger answer and drops it.
export interface CityValue {
  code: string | null
  text: string
}

// An unfilled field - and what a filter row is cleared back to.
export const EMPTY_CITY: CityValue = { code: null, text: '' }

// What the field sends to the server: a district code, or the text of 其他（手填） - never both, which is the rule the
// server enforces as well. `blanks` also sends the empty pair, which is how an edit says "no Base地 at all" (leaving
// both out means "unchanged").
export function cityFields(value: CityValue, blanks = false): { district_code?: string | null; base_city?: string } {
  const typed = value.code === null || value.code === CITY_OTHER // the 其他 side; CITY_NONE sends neither
  if (!typed && value.code && value.code !== CITY_NONE) return { district_code: value.code }
  const text = typed ? value.text.trim() : ''
  if (text) return { base_city: text }
  return blanks ? { district_code: null, base_city: '' } : {}
}
