import type { ReactNode } from 'react'
import { Box, Card, CardContent } from '@mui/material'

interface ListPageShellProps {
  filters?: ReactNode // filter/search row, rendered in a fixed header area
  children: ReactNode // the table (fills remaining height)
}

// Standard full-screen list-page layout: a column-flex root that fills the
// viewport below the top bar, a Card holding an optional fixed filter row and
// a flexible table area. Replaces the root+Card+inner-Box chain that was
// duplicated across the list pages, so they share one height strategy.
export function ListPageShell({ filters, children }: ListPageShellProps) {
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>
      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        {filters && <CardContent sx={{ flexShrink: 0 }}>{filters}</CardContent>}
        <Box sx={{ flex: 1, minHeight: 0, px: 2, pb: 2, pt: filters ? 0 : 2 }}>
          {children}
        </Box>
      </Card>
    </Box>
  )
}
