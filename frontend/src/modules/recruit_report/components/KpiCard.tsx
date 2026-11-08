import type { ReactNode } from 'react'
import { Box, Text, mergeSx, type Sx } from '@/ui'

interface KpiCardProps {
  label: string
  value: ReactNode
  // the small line under the figure
  hint?: ReactNode
  color: string // a theme palette path, e.g. 'info.main'
  icon: ReactNode
  testId?: string
  sx?: Sx // where the card sits in the dashboard's grid
}

// The outlined panel of a card: the border and radius the theme gave MUI's cards. The content inside carries the
// padding, as MUI's card content did.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: '12px' } as const
const CONTENT = { flex: 1, display: 'flex', gap: 1.5, alignItems: 'center', p: 2 } as const

// One figure of a dashboard: an icon, the figure and what it counts. Dashboards use these (the "no big stat cards"
// rule is for the tables above a list).
// A column, so the content stays centred when the dashboard makes every card of a row the same height.
export function KpiCard({ label, value, hint, color, icon, testId, sx }: KpiCardProps) {
  return (
    <Box data-testid={testId} sx={mergeSx(CARD, { display: 'flex', flexDirection: 'column' }, sx)}>
      <Box sx={CONTENT}>
        <Box sx={{ width: 40, height: 40, borderRadius: 2, display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0, color, bgcolor: 'action.hover' }}>{icon}</Box>
        <Box sx={{ minWidth: 0 }}>
          <Text variant="h5" sx={{ fontWeight: 700, lineHeight: 1.1 }}>{value}</Text>
          <Text variant="body2" color="text.secondary" sx={{ mt: 0.25 }}>{label}</Text>
          {hint && <Text variant="caption" color="text.secondary" component="div" sx={{ mt: 0.5 }}>{hint}</Text>}
        </Box>
      </Box>
    </Box>
  )
}

// A row of cards that wraps by the width of the screen.
export function KpiRow({ children }: { children: ReactNode }) {
  return <Box sx={{ display: 'grid', gridTemplateColumns: { xs: 'repeat(2, 1fr)', md: 'repeat(4, 1fr)', xl: 'repeat(auto-fit, minmax(190px, 1fr))' }, gap: 2 }}>{children}</Box>
}
