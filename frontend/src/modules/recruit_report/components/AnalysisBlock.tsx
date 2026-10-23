import type { ReactNode } from 'react'
import { Box, Button, Card, CardContent, CircularProgress, FormControl, InputLabel, MenuItem, Select, Typography } from '@mui/material'
import { Download as DownloadIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'

interface AnalysisBlockProps {
  title: string
  hint: string
  testId: string
  controls?: ReactNode
  onExport: () => void
  exporting: boolean
  loading: boolean
  failed: boolean
  onRetry: () => void
  children: ReactNode
}

// One report of the analysis tab: its own title, what it counts, its own controls, export button and states. A block
// that fails or is still loading does not hold up the others.
export function AnalysisBlock({ title, hint, testId, controls, onExport, exporting, loading, failed, onRetry, children }: AnalysisBlockProps) {
  const { t } = useTranslation()
  return (
    <Card variant="outlined" data-testid={testId}>
      <CardContent>
        <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap' }}>
          <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>{title}</Typography>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            {controls}
            <Button size="small" variant="outlined" startIcon={exporting ? <CircularProgress size={14} /> : <DownloadIcon />} disabled={exporting} onClick={onExport}>
              {t('report.layout.export')}
            </Button>
          </Box>
        </Box>
        <Typography variant="caption" color="text.secondary" component="div" sx={{ mb: 1.5 }}>{hint}</Typography>
        {failed ? <LoadErrorAlert onRetry={onRetry} /> : loading ? <Typography color="text.secondary">{t('common.message.loading')}</Typography> : children}
      </CardContent>
    </Card>
  )
}

interface OptionSelectProps<V extends string> {
  label: string
  value: V
  options: { value: V; label: string }[]
  onChange: (value: V) => void
}

// A small choice box for what a block groups by (or filters on).
export function OptionSelect<V extends string>({ label, value, options, onChange }: OptionSelectProps<V>) {
  const id = `opt-${label}`
  return (
    <FormControl size="small" sx={{ minWidth: 130 }}>
      <InputLabel id={id}>{label}</InputLabel>
      <Select labelId={id} value={value} label={label} onChange={(e) => onChange(e.target.value as V)}>
        {options.map((o) => <MenuItem key={o.value} value={o.value}>{o.label}</MenuItem>)}
      </Select>
    </FormControl>
  )
}
