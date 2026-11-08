import palette from '@/theme/palette'

// A deliberately small subset of the MUI `sx` language, compiled to plain CSS.
//
// `sx` is spread over ~1,850 call sites across the app, so rewriting every one of
// them at the same time as the components would make the migration impossible to
// review. Instead `Box`/`Text` keep accepting `sx` and this module turns it into a
// hashed class with a single generated stylesheet. Supported on purpose:
// plain declarations, the spacing shorthands, palette tokens, `&`/at-rule nesting,
// and breakpoints, written either as an object (`p: { xs: 1.5, sm: 2 }`) or as an array.
//
// This is transitional: the plan ends with `sx` gone from the app (stage 6).

export type SxValue = string | number | undefined | null
export type SxObject = { [key: string]: SxValue | SxObject | readonly SxValue[] }
export type Sx = SxObject | readonly SxObject[] | false | null | undefined

const SPACING = 8
const SHAPE_RADIUS = 6

const BREAKPOINTS: readonly [string, number][] = [
  ['sm', 600],
  ['md', 900],
  ['lg', 1200],
  ['xl', 1536],
]

const BREAKPOINT_KEYS = new Set(['xs', ...BREAKPOINTS.map(([key]) => key)])

// `{ xs: 1.5, sm: 2 }`: every key is a breakpoint, so this is a value that changes with width,
// not a nested selector.
const isBreakpointMap = (value: SxObject | readonly SxValue[]): boolean => {
  const keys = Object.keys(value)
  return keys.length > 0 && keys.every((key) => BREAKPOINT_KEYS.has(key))
}

// Properties whose number is a length in pixels, not a spacing multiplier.
const UNITLESS = new Set([
  'flex', 'flexGrow', 'flexShrink', 'fontWeight', 'lineHeight', 'opacity', 'zIndex', 'order',
  'gridRow', 'gridColumn', 'aspectRatio', 'animationIterationCount', 'animationDelay',
  'animationDuration', 'tabSize', 'columnCount', 'fontVariantNumeric', 'textTransform',
  'whiteSpace', 'mixBlendMode', 'pointerEvents',
])

// m/p and friends are multiplied by the spacing unit, like MUI does.
const SPACING_PROPS: Record<string, readonly string[]> = {
  m: ['margin'],
  mt: ['marginTop'],
  mr: ['marginRight'],
  mb: ['marginBottom'],
  ml: ['marginLeft'],
  mx: ['marginLeft', 'marginRight'],
  my: ['marginTop', 'marginBottom'],
  p: ['padding'],
  pt: ['paddingTop'],
  pr: ['paddingRight'],
  pb: ['paddingBottom'],
  pl: ['paddingLeft'],
  px: ['paddingLeft', 'paddingRight'],
  py: ['paddingTop', 'paddingBottom'],
  gap: ['gap'],
  rowGap: ['rowGap'],
  columnGap: ['columnGap'],
}

// Numeric values of these are spacing units too (MUI treats them as spacing).
const SPACING_VALUE_PROPS = new Set(['gap', 'rowGap', 'columnGap'])

const RENAMED: Record<string, string> = {
  bgcolor: 'backgroundColor',
  textAlign: 'textAlign',
  whiteSpace: 'whiteSpace',
}

function kebab(name: string): string {
  return name.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)
}

function resolveToken(value: string): string {
  if (value === 'divider') return palette.divider
  if (!value.includes('.') || /\s/.test(value)) return value
  let node: unknown = palette
  for (const part of value.split('.')) {
    if (typeof node !== 'object' || node === null || !(part in node)) return value
    node = (node as Record<string, unknown>)[part]
  }
  return typeof node === 'string' ? node : value
}

// `border: 1` is MUI's shorthand for a hairline border of the current colour, not a one-pixel
// `border` with no style (which draws nothing).
const BORDER_WIDTH_PROPS = new Set(['border', 'borderTop', 'borderRight', 'borderBottom', 'borderLeft'])

function toCssValue(prop: string, value: string | number): string {
  if (typeof value === 'string') return resolveToken(value)
  if (UNITLESS.has(prop)) return String(value)
  if (prop === 'borderRadius') return `${value * SHAPE_RADIUS}px`
  if (BORDER_WIDTH_PROPS.has(prop)) return `${value}px solid`
  return `${value}px`
}

function declarations(prop: string, value: string | number | readonly SxValue[]): [string, string][] {
  const cssProp = RENAMED[prop] ?? prop
  const spacing = SPACING_PROPS[cssProp]
  const targets = spacing ?? [cssProp]
  return targets.map((target) => {
    const scaled = typeof value === 'number' && (SPACING_VALUE_PROPS.has(target) || Boolean(spacing)) ? value * SPACING : value
    return [kebab(target), toCssValue(target, scaled as string | number)]
  })
}

function serializeObject(obj: SxObject): string {
  return Object.entries(obj)
    .filter(([, v]) => v != null && typeof v !== 'object')
    .map(([k, v]) => `${k}:${String(v)}`)
    .join(';')
}

function emit(selector: string, obj: SxObject, out: string[]): void {
  const decls: string[] = []
  const nested: (() => void)[] = []

  for (const [rawKey, rawValue] of Object.entries(obj)) {
    if (rawValue == null) continue

    if (Array.isArray(rawValue)) {
      // breakpoint array: [base, sm, md, lg, xl], each value a min-width query like the object form
      rawValue.forEach((v, i) => {
        if (v == null) return
        const minWidth = i === 0 ? 0 : BREAKPOINTS[i - 1]?.[1]
        if (minWidth == null) return
        const body = declarations(rawKey, v).map(([p, val]) => `${p}:${val}`).join(';')
        nested.push(() => out.push(`@media (min-width:${minWidth}px){${selector}{${body}}}`))
      })
      continue
    }

    if (typeof rawValue === 'object' && !Array.isArray(rawValue) && isBreakpointMap(rawValue)) {
      // Breakpoint object: every value becomes a min-width media query, `xs` included (as
      // `min-width: 0`). Nothing is declared unconditionally, which is what the MUI `sx` did:
      // a test environment without media-query support then sees the element's own default
      // instead of the narrow-screen value (`display: none` would hide the desktop sidebar).
      for (const [key, value] of Object.entries(rawValue as SxObject)) {
        if (value == null || typeof value === 'object') continue
        const minWidth = key === 'xs' ? 0 : BREAKPOINTS.find(([name]) => name === key)?.[1]
        if (minWidth == null) continue
        const body = declarations(rawKey, value).map(([p, val]) => `${p}:${val}`).join(';')
        nested.push(() => out.push(`@media (min-width:${minWidth}px){${selector}{${body}}}`))
      }
      continue
    }

    if (typeof rawValue === 'object') {
      if (rawKey.startsWith('@keyframes')) {
        // global on purpose: the animation name is shared by every instance
        nested.push(() => out.push(`${rawKey}{${serializeObject(rawValue as SxObject)}}`))
        continue
      }
      const child = rawKey.startsWith('&')
        ? rawKey.replace(/&/g, selector)
        : rawKey.startsWith('@')
          ? rawKey
          : `${selector} ${rawKey}`
      if (rawKey.startsWith('@')) {
        nested.push(() => {
          const inner: string[] = []
          emit(selector, rawValue as SxObject, inner)
          out.push(`${rawKey}{${inner.join('')}}`)
        })
      } else {
        nested.push(() => emit(child, rawValue as SxObject, out))
      }
      continue
    }

    decls.push(...declarations(rawKey, rawValue).map(([p, v]) => `${p}:${v}`))
  }

  if (decls.length) out.push(`${selector}{${decls.join(';')}}`)
  for (const run of nested) run()
}

let sheet: HTMLStyleElement | null = null
const classByRules = new Map<string, string>()
let counter = 0

function inject(rules: string[]): void {
  if (typeof document === 'undefined') return
  if (!sheet) {
    sheet = document.createElement('style')
    sheet.setAttribute('data-ui-styles', '')
    document.head.appendChild(sheet)
  }
  sheet.appendChild(document.createTextNode(rules.join('\n')))
}

/** Merge `sx` (objects or arrays of objects) into one object, later entries winning. */
export function mergeSx(...items: (Sx | undefined)[]): SxObject {
  const out: SxObject = {}
  for (const item of items) {
    if (!item) continue
    for (const obj of Array.isArray(item) ? item : [item]) Object.assign(out, obj)
  }
  return out
}

/** Compile an sx object to a class name, generating the stylesheet on first use. */
export function sxClass(sx: Sx): string {
  const merged = mergeSx(sx)
  const keys = Object.keys(merged)
  if (keys.length === 0) return ''

  const signature = JSON.stringify(merged)
  const cached = classByRules.get(signature)
  if (cached) return cached

  counter += 1
  const className = `ui-${counter.toString(36)}`
  classByRules.set(signature, className)
  const rules: string[] = []
  emit(`.${className}`, merged, rules)
  inject(rules)
  return className
}

/** Reset the compiled styles. Tests only. */
export function resetSxCache(): void {
  classByRules.clear()
  sheet?.remove()
  sheet = null
  counter = 0
}

/** Join class names, dropping falsy ones. */
export function cx(...names: (string | false | null | undefined)[]): string {
  return names.filter(Boolean).join(' ')
}
