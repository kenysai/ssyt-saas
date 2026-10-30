import { TextField } from '@mui/material'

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
    <TextField
      size="small"
      type="date"
      label={label}
      value={value}
      error={error}
      helperText={helperText}
      onChange={(e) => onChange(e.target.value)}
      slotProps={{ inputLabel: { shrink: true } }}
      sx={{ width: 150 }}
    />
  )
}
