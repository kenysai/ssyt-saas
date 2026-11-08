import { createElement, forwardRef, type ElementType, type HTMLAttributes, type ReactNode } from 'react'
import { cx, sxClass, type Sx } from './css'

export interface BoxProps extends Omit<HTMLAttributes<HTMLElement>, 'color'> {
  /** The element to render. Defaults to a div. */
  component?: ElementType
  sx?: Sx
  children?: ReactNode
  // The few element attributes `component` switches to in this codebase (a button, an image, an svg icon).
  type?: 'button' | 'submit' | 'reset'
  src?: string
  alt?: string
  viewBox?: string
  fill?: string
}

/**
 * The layout primitive of the app: a `div` (or `component`) whose look comes from `sx`.
 *
 * It exists so the ~940 `Box` call sites of the MUI era keep their styling while the
 * components underneath become antd. `sx` is compiled to a static class (see `css.ts`),
 * so no styling runtime is shipped.
 */
export const Box = forwardRef<HTMLElement, BoxProps>(function Box({ component = 'div', sx, className, ...rest }, ref) {
  return createElement(component, {
    ...rest,
    ref,
    className: cx(className, sxClass(sx)),
  })
})
