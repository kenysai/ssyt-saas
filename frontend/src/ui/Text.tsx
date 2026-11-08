import { createElement, forwardRef, type ElementType, type HTMLAttributes, type ReactNode } from 'react'
import { cx, sxClass, type Sx, type SxObject } from './css'

export type TextVariant =
  | 'h1' | 'h2' | 'h3' | 'h4' | 'h5' | 'h6'
  | 'subtitle1' | 'subtitle2'
  | 'body1' | 'body2'
  | 'caption' | 'overline' | 'button'
  | 'inherit'

// The type scale the app already uses (see theme/theme.ts), so a converted page keeps
// its density: 24/20/18/16/15/14 headings, 14 body, 13 secondary body, 12 caption.
const VARIANTS: Record<Exclude<TextVariant, 'inherit'>, SxObject> = {
  h1: { fontSize: 24, fontWeight: 600, lineHeight: 1.3, letterSpacing: '-0.02em', fontVariantNumeric: 'tabular-nums' },
  h2: { fontSize: 20, fontWeight: 600, lineHeight: 1.35, letterSpacing: '-0.015em', fontVariantNumeric: 'tabular-nums' },
  h3: { fontSize: 18, fontWeight: 600, lineHeight: 1.4, fontVariantNumeric: 'tabular-nums' },
  h4: { fontSize: 16, fontWeight: 600, lineHeight: 1.4, fontVariantNumeric: 'tabular-nums' },
  h5: { fontSize: 15, fontWeight: 600, lineHeight: 1.4 },
  h6: { fontSize: 14, fontWeight: 600, lineHeight: 1.5 },
  subtitle1: { fontSize: 16, fontWeight: 400, lineHeight: 1.75 },
  subtitle2: { fontSize: 14, fontWeight: 500, lineHeight: 1.57 },
  body1: { fontSize: 14, lineHeight: 1.5 },
  body2: { fontSize: 13, lineHeight: 1.5 },
  caption: { fontSize: 12, lineHeight: 1.4 },
  overline: { fontSize: 12, lineHeight: 2.66, textTransform: 'uppercase' },
  button: { fontSize: 13, fontWeight: 500 },
}

const ELEMENTS: Record<Exclude<TextVariant, 'inherit'>, ElementType> = {
  h1: 'h1', h2: 'h2', h3: 'h3', h4: 'h4', h5: 'h5', h6: 'h6',
  subtitle1: 'h6', subtitle2: 'h6',
  body1: 'p', body2: 'p',
  caption: 'span', overline: 'span', button: 'span',
}

export interface TextProps extends Omit<HTMLAttributes<HTMLElement>, 'color'> {
  variant?: TextVariant
  /** Element to render; defaults to the heading/paragraph tag of the variant. */
  component?: ElementType
  /** Palette path such as `text.secondary`, or any CSS colour. */
  color?: string
  align?: 'inherit' | 'left' | 'center' | 'right' | 'justify'
  noWrap?: boolean
  gutterBottom?: boolean
  sx?: Sx
  children?: ReactNode
}

/**
 * Text with the app's type scale. Renders the variant's semantic element by default
 * (`h5` → `h5`, `body2` → `p`, `caption` → `span`), so headings and paragraphs keep
 * their role in tests and for screen readers.
 */
export const Text = forwardRef<HTMLElement, TextProps>(function Text(
  { variant = 'body1', component, color, align, noWrap, gutterBottom, sx, className, ...rest },
  ref,
) {
  const scale = variant === 'inherit' ? {} : VARIANTS[variant]
  const style: SxObject = {
    // The browser's own margins on h1–h6 and p would push a page's first line down by a line and
    // a half; the type scale is the only spacing this text gets (as MUI's Typography was).
    margin: 0,
    ...scale,
    ...(color ? { color } : {}),
    ...(align ? { textAlign: align } : {}),
    ...(noWrap ? { overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' } : {}),
    ...(gutterBottom ? { marginBottom: '0.35em' } : {}),
  }

  return createElement(component ?? (variant === 'inherit' ? 'span' : ELEMENTS[variant]), {
    ...rest,
    ref,
    className: cx(className, sxClass(style), sxClass(sx)),
  })
})

/** The name the pages used before the migration; same component. */
export const Typography = Text
export type TypographyProps = TextProps
