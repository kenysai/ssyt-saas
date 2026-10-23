import { Box, Typography } from '@mui/material'
import { barWidth } from '../utils'

export interface DistRow {
  key: string
  label: string
  count: number
}

// A list of labelled counts as horizontal bars, each drawn against the biggest (a distribution: salary, years of
// experience, candidate status, reasons ...). A row with nobody keeps its line, with no bar.
export function DistBars({ rows, empty, testId }: { rows: DistRow[]; empty?: string; testId?: string }) {
  if (rows.length === 0 || rows.every((r) => r.count === 0)) {
    return <Typography variant="body2" color="text.secondary" sx={{ py: 2 }}>{empty}</Typography>
  }
  const max = Math.max(...rows.map((r) => r.count))
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.25 }} data-testid={testId}>
      {rows.map((r) => (
        <Box key={r.key}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 0.25 }}>
            <Typography variant="caption" color="text.secondary">{r.label}</Typography>
            <Typography variant="caption" sx={{ fontWeight: 600 }}>{r.count}</Typography>
          </Box>
          <Box sx={{ height: 8, borderRadius: 4, bgcolor: 'action.hover', overflow: 'hidden' }}>
            <Box sx={{ height: '100%', width: `${r.count > 0 ? Math.max(barWidth(r.count, max), 2) : 0}%`, bgcolor: 'primary.main', borderRadius: 4 }} />
          </Box>
        </Box>
      ))}
    </Box>
  )
}
