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
export function DateField({ label, value, onChange, error, helperText }: DateFieldProps) {
  return (
    <Field label={label} error={error} helperText={helperText} sx={{ width: 150 }}>
      <Input type="date" value={value} onChange={(e) => onChange(e.target.value)} />
    </Field>
  )
}
