import type { ReactNode } from 'react'
import { Box, Typography } from '@mui/material'

// One "label  value" row inside a DetailSection; an empty value shows a dash.
export function DetailField({ label, children }: { label: string; children?: ReactNode }) {
  const empty = children == null || children === '' || children === false
  return (
    <Box sx={{ display: 'flex', gap: 2, py: 1, alignItems: 'baseline', borderBottom: '1px solid', borderColor: 'divider', '&:last-child': { borderBottom: 0 } }}>
      <Typography variant="body2" color="text.secondary" sx={{ width: 96, flexShrink: 0 }}>{label}</Typography>
      <Typography variant="body2" component="div" color={empty ? 'text.disabled' : 'text.primary'} sx={{ flex: 1, minWidth: 0, wordBreak: 'break-word' }}>
        {empty ? '—' : children}
      </Typography>
    </Box>
  )
}
