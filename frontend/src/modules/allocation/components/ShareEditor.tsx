import { useTranslation } from 'react-i18next'
import { Box, TextField, Typography } from '@mui/material'
import { sharesTotal, type ShareRow } from './shares'

interface ShareEditorProps {
  rows: ShareRow[]
  onChange: (key: number, pct: number) => void
}

export function ShareEditor({ rows, onChange }: ShareEditorProps) {
  const { t } = useTranslation()
  const total = sharesTotal(rows)
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
      <Typography variant="body2" color="text.secondary">{t('allocation.shares.help')}</Typography>
      {rows.map(r => (
        <Box key={r.key} sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <Typography variant="body2" sx={{ flex: 1 }}>{r.label}</Typography>
          <TextField
            size="small"
            type="number"
            value={r.pct}
            onChange={(e) => onChange(r.key, Number(e.target.value))}
            sx={{ width: 110 }}
            slotProps={{ htmlInput: { min: 1, max: 100 }, input: { endAdornment: '%' } }}
          />
        </Box>
      ))}
      <Typography variant="subtitle2" color={total === 100 ? 'text.primary' : 'error'} sx={{ textAlign: 'right' }}>
        {t('allocation.shares.total', { total })}
      </Typography>
    </Box>
  )
}
