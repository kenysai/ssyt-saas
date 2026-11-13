import { cloneElement, useId, type ReactElement, type ReactNode } from 'react'
import { cx, sxClass, type Sx } from './css'

// A labelled form control: the visible label, the control and its help line.
//
// The label is a real `<label for>` and the control carries the id, so a field is still found by
// its name (`getByLabelText('姓名')`); the help line is what `aria-describedby` points at, and an
// error turns the control red through antd's own `status`. The control is a single antd input
// (`Input`, `Input.TextArea`, `InputNumber`, `Select`, `DatePicker`, `AutoComplete`, …) — nothing
// here wraps or replaces it.
const COLUMN: Sx = {
  display: 'flex',
  flexDirection: 'column',
  gap: '4px',
  minWidth: 0,
  // antd's inline controls size themselves to their content; a labelled field fills the column.
  '& .ant-select, & .ant-picker, & .ant-input-number, & .ant-cascader, & .ant-tree-select': { width: '100%' },
}
const LABEL: Sx = { fontSize: 13, fontWeight: 500, color: 'text.secondary', display: 'flex', gap: '4px' }
// The asterisk is drawn by the label's own decoration: a text node next to the label would become
// part of the field's name, and the name has to stay exactly what the label says.
const REQUIRED: Sx = { '&::after': { content: '"*"', color: 'error.main', marginLeft: '4px' } }
const HELP: Sx = { fontSize: 12, lineHeight: 1.5, color: 'text.secondary' }
const HELP_ERROR: Sx = { color: 'error.main' }

// A name for a control that must not show it — a tick box inside a table cell, where the cell's own
// text says something else. antd's `Checkbox` takes no `aria-label`, so the name comes from a label
// tied to the control's id, kept out of sight.
const SR_ONLY: Sx = {
  position: 'absolute',
  width: 1,
  height: 1,
  padding: 0,
  margin: -1,
  overflow: 'hidden',
  clip: 'rect(0 0 0 0)',
  whiteSpace: 'nowrap',
  border: 0,
}

export function HiddenLabel({ htmlFor, children }: { htmlFor: string; children: ReactNode }) {
  return (
    <label htmlFor={htmlFor} className={sxClass(SR_ONLY)}>
      {children}
    </label>
  )
}

interface FieldProps {
  label?: ReactNode
  required?: boolean
  helperText?: ReactNode
  error?: boolean
  sx?: Sx
  children: ReactElement<Record<string, unknown>>
}

export function Field({ label, required, helperText, error, sx, children }: FieldProps) {
  const id = useId()
  const helpId = `${id}-help`
  const controlId = (children.props.id as string | undefined) ?? id
  // Chromium counts the `::after` asterisk as part of the label element's text, so a required
  // field would answer to "姓名 *" in a real browser. An explicit name keeps it exactly the
  // label, which is what the tests and screen readers ask for; a name the caller set wins.
  const ariaLabel = children.props['aria-label'] ?? (typeof label === 'string' ? label : undefined)
  // The help line is added to what the control already points at, not put in its place: a filter box
  // and a named control both describe themselves (see components/antd/FilterControls.tsx).
  const ownDescribedBy = children.props['aria-describedby'] as string | undefined
  const describedBy = [ownDescribedBy, helperText != null && helperText !== '' ? helpId : undefined]
    .filter(Boolean)
    .join(' ')
  const control = cloneElement(children, {
    id: controlId,
    status: error ? 'error' : children.props.status,
    // None of these may be written as `undefined`: `cloneElement` copies a key even then, and the value
    // it copies over is the one the control gave itself. A Field used only as a width box (no label)
    // would otherwise take the name and the description away from the control inside it.
    ...(describedBy === '' ? {} : { 'aria-describedby': describedBy }),
    ...(required ? { 'aria-required': true } : {}),
    ...(ariaLabel === undefined ? {} : { 'aria-label': ariaLabel }),
  })
  return (
    <div className={cx(sxClass(COLUMN), sxClass(sx))}>
      {label != null && (
        <label htmlFor={controlId} className={cx(sxClass(LABEL), sxClass(required ? REQUIRED : undefined))}>
          {label}
        </label>
      )}
      {control}
      {helperText != null && helperText !== '' && (
        <div id={helpId} className={cx(sxClass(HELP), sxClass(error ? HELP_ERROR : undefined))}>
          {helperText}
        </div>
      )}
    </div>
  )
}
