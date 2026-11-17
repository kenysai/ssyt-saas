import { Box, Text } from '@/ui'
import { barWidth } from '../utils'

export interface DistRow {
  key: string
  label: string
  count: number
}

// A list of labelled counts as horizontal bars, each drawn against the biggest (a distribution: salary, years of
// experience, candidate status, reasons ...). A row with nobody keeps its line, with no bar.
// `fill` spreads the rows over the height the card gives them (a card standing next to a taller one), so the bars are
// not all crowded at the top with blank space below.
export function DistBars({ rows, empty, testId, fill = false }: { rows: DistRow[]; empty?: string; testId?: string; fill?: boolean }) {
  if (rows.length === 0 || rows.every((r) => r.count === 0)) {
    return <Text variant="body2" color="text.secondary" sx={{ py: 2 }}>{empty}</Text>
  }
  const max = Math.max(...rows.map((r) => r.count))
  // The bar is drawn against the biggest row so it can be read at a glance, and the share says how much of the whole
  // it is: the two answer different questions, and a count of 2 against 7 says nothing about either.
  const sum = rows.reduce((n, r) => n + r.count, 0)
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, height: fill ? '100%' : undefined }} data-testid={testId}>
      {rows.map((r) => (
        <Box key={r.key} sx={fill ? { flex: '1 0 auto', display: 'flex', flexDirection: 'column', justifyContent: 'center' } : undefined}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 0.25 }}>
            <Text variant="caption" color="text.secondary">{r.label}</Text>
            <Box sx={{ display: 'flex', gap: 0.75 }}>
              <Text variant="caption" sx={{ fontWeight: 600 }}>{r.count}</Text>
              {sum > 0 && <Text variant="caption" color="text.secondary">{Math.round((r.count / sum) * 100)}%</Text>}
            </Box>
          </Box>
          <Box sx={{ height: 6, borderRadius: 3, bgcolor: 'action.hover', overflow: 'hidden' }}>
            <Box sx={{ height: '100%', width: `${r.count > 0 ? Math.max(barWidth(r.count, max), 2) : 0}%`, bgcolor: 'primary.main', borderRadius: 3 }} />
          </Box>
        </Box>
      ))}
    </Box>
  )
}
