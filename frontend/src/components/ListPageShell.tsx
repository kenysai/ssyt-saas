import type { ReactNode } from 'react'
import { Box, Card, CardContent } from '@mui/material'
import { CONTROL_HEIGHT } from './PageToolbar'

interface ListPageShellProps {
  filters?: ReactNode // filter/search row, rendered in a fixed header area
  actions?: ReactNode // page-level action buttons, right-aligned in the same header row
  children: ReactNode // the table (fills remaining height)
}

// Standard full-screen list-page layout: a column-flex root that fills the
// viewport below the top bar, a Card holding an optional fixed filter/actions
// row and a flexible table area. Replaces the root+Card+inner-Box chain that
// was duplicated across the list pages, so they share one height strategy.
export function ListPageShell({ filters, actions, children }: ListPageShellProps) {
  const hasHeader = filters || actions
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden', border: 'none', boxShadow: 'none' }}>
        {hasHeader && (
          <CardContent
            sx={{
              flexShrink: 0,
              display: 'flex',
              gap: 2,
              flexWrap: 'wrap',
              alignItems: 'center',
              '& .MuiButton-root': { height: CONTROL_HEIGHT },
            }}
          >
            <Box sx={{ flex: 1, display: 'flex', gap: 2, flexWrap: 'wrap', alignItems: 'center' }}>{filters}</Box>
            {actions && <Box sx={{ display: 'flex', gap: 1, flexShrink: 0 }}>{actions}</Box>}
          </CardContent>
        )}
        <Box sx={{ flex: 1, minHeight: 0, px: 2, pb: 2, pt: hasHeader ? 0 : 2 }}>
          {children}
        </Box>
      </Card>
    </Box>
  )
}
