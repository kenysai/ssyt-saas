import { createElement, type TdHTMLAttributes, type ThHTMLAttributes, type TableHTMLAttributes } from 'react'
import { cx, sxClass, type Sx } from './css'

// A plain table for the grids antd's Table cannot express: cells that span rows or columns,
// a form control in every row, or a header that has to stick inside a scrolling box.
// The numbers are the antd Table tokens (theme/antdTheme.ts: components.Table), so a plain
// table and a converted `AntDataTable` sit on the same 13px/44px rhythm.
const TABLE = { width: '100%', borderCollapse: 'collapse', tableLayout: 'auto', fontSize: 13 } as const
const CELL = {
  p: '12px',
  borderBottom: '1px solid',
  borderColor: 'divider',
  fontSize: 13,
  lineHeight: 1.5,
  textAlign: 'left',
  verticalAlign: 'inherit',
  fontVariantNumeric: 'tabular-nums',
} as const
const ROW_HEIGHT = 44
const HEAD_HEIGHT = 45
// The header is what AntDataTable draws (theme/antdTheme.ts, components.Table): no band behind it, a 1px rule in
// grey.100 under it, and one line of 19.5px text on 12px of padding = 45px. A sticky header has to paint its own
// ground, or the rows scroll through it, so it takes the card's white instead of a grey.
const HEAD = {
  ...CELL,
  borderColor: 'grey.100',
  fontWeight: 600,
  color: 'text.secondary',
  bgcolor: 'background.paper',
  position: 'sticky',
  top: 0,
  zIndex: 1,
  whiteSpace: 'nowrap',
} as const

type Align = 'left' | 'center' | 'right'

export function Table({ sx, className, children, ...rest }: TableHTMLAttributes<HTMLTableElement> & { sx?: Sx }) {
  return createElement(
    'table',
    { ...rest, className: cx(sxClass(TABLE), sxClass(sx), className) },
    children,
  )
}

export function Th({
  align = 'left',
  sx,
  className,
  children,
  ...rest
}: ThHTMLAttributes<HTMLTableCellElement> & { align?: Align; sx?: Sx }) {
  return createElement(
    'th',
    {
      ...rest,
      scope: 'col',
      className: cx(sxClass(HEAD), sxClass({ textAlign: align, height: HEAD_HEIGHT }), sxClass(sx), className),
    },
    children,
  )
}

export function Td({
  align = 'left',
  sx,
  className,
  children,
  ...rest
}: TdHTMLAttributes<HTMLTableCellElement> & { align?: Align; sx?: Sx }) {
  return createElement(
    'td',
    {
      ...rest,
      className: cx(sxClass(CELL), sxClass({ textAlign: align, height: ROW_HEIGHT }), sxClass(sx), className),
    },
    children,
  )
}
