import { Input } from 'antd'
import { Field } from '@/ui'

interface DateFieldProps {
  label: string
  value: string
  onChange: (value: string) => void
  error?: boolean
  helperText?: string
}

// A day (YYYY-MM-DD) typed or picked. The browser's own date box: the page needs no more than that.
//
// The name rides in the box, the way every other filter row carries it (FilterInput, FilterSelect). Written above
// the box it cost the strip a whole extra line — 56px against the 32px every list page's filter row takes — and the
// strip is where the page's content starts. The Field is the width box here; it still lends the control its error
// state and its help line.
export function DateField({ label, value, onChange, error, helperText }: DateFieldProps) {
  return (
    <Field error={error} helperText={helperText} sx={{ width: 200 }}>
      <Input type="date" aria-label={label} prefix={label} value={value} onChange={(e) => onChange(e.target.value)} />
    </Field>
  )
}
