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
// row and a flexible table area. It adds no padding of its own (the layout's panel does). Replaces the root+Card+inner-Box chain that
// was duplicated across the list pages, so they share one height strategy.
export function ListPageShell({ filters, actions, children }: ListPageShellProps) {
  const hasHeader = filters || actions
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      {/* not clipped (overflow visible): its edge is the content edge now, so a clip would cut focus rings and shadows of the controls at the edge */}
      <Card sx={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column', overflow: 'visible', border: 'none', boxShadow: 'none', borderRadius: 0 }}>
        {hasHeader && (
          <CardContent
            sx={{
              flexShrink: 0,
              p: 0,
              pb: 2,
              '&:last-child': { pb: 2 },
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
        <Box sx={{ flex: 1, minHeight: 0 }}>
          {children}
        </Box>
      </Card>
    </Box>
  )
}
