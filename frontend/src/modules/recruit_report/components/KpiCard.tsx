import type { ReactNode } from 'react'
import { Box, Card, CardContent, Typography } from '@mui/material'
import type { SxProps, Theme } from '@mui/material'

interface KpiCardProps {
  label: string
  value: ReactNode
  // the small line under the figure
  hint?: ReactNode
  color: string // a theme palette path, e.g. 'info.main'
  icon: ReactNode
  testId?: string
  sx?: SxProps<Theme> // where the card sits in the dashboard's grid
}

// One figure of a dashboard: an icon, the figure and what it counts. Dashboards use these (the "no big stat cards"
// rule is for the tables above a list).
// A column, so the content stays centred when the dashboard makes every card of a row the same height.
export function KpiCard({ label, value, hint, color, icon, testId, sx }: KpiCardProps) {
  return (
    <Card variant="outlined" data-testid={testId} sx={[{ display: 'flex', flexDirection: 'column' }, ...(Array.isArray(sx) ? sx : [sx])]}>
      <CardContent sx={{ flex: 1, display: 'flex', gap: 1.5, alignItems: 'center', '&:last-child': { pb: 2 } }}>
        <Box sx={{ width: 40, height: 40, borderRadius: 2, display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0, color, bgcolor: 'action.hover' }}>{icon}</Box>
        <Box sx={{ minWidth: 0 }}>
          <Typography variant="h5" sx={{ fontWeight: 700, lineHeight: 1.1 }}>{value}</Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.25 }}>{label}</Typography>
          {hint && <Typography variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>{hint}</Typography>}
        </Box>
      </CardContent>
    </Card>
  )
}

// A row of cards that wraps by the width of the screen.
export function KpiRow({ children }: { children: ReactNode }) {
  return <Box sx={{ display: 'grid', gridTemplateColumns: { xs: 'repeat(2, 1fr)', md: 'repeat(4, 1fr)', xl: 'repeat(auto-fit, minmax(190px, 1fr))' }, gap: 2 }}>{children}</Box>
}
