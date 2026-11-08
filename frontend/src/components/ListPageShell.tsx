import type { ReactNode } from 'react'
import { Box } from '@/ui'
import { CONTROL_HEIGHT } from './PageToolbar'
import { PageTitle } from './PageTitle'

interface ListPageShellProps {
  filters?: ReactNode // filter/search row, rendered in a fixed header area
  actions?: ReactNode // page-level action buttons, right-aligned in the same header row
  selectionBar?: ReactNode // optional contextual batch-action bar shown when rows are selected
  // The page names itself from the route by default; a page that is one tab of another page
  // (invoice history inside the invoice tool) turns its own title off.
  showTitle?: boolean
  children: ReactNode // the table (fills remaining height)
}

// Standard full-screen list-page layout: a column-flex root that fills the
// viewport below the top bar, an optional fixed filter/actions row and a flexible
// table area. It adds no padding of its own (the layout's panel does). Replaces the root+Card+inner-Box chain that
// was duplicated across the list pages, so they share one height strategy.
export function ListPageShell({ filters, actions, selectionBar, showTitle = true, children }: ListPageShellProps) {
  const hasHeader = filters || actions
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      {showTitle && <PageTitle />}
      {/* not clipped (overflow visible): its edge is the content edge now, so a clip would cut focus rings and shadows of the controls at the edge */}
      <Box sx={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column', overflow: 'visible' }}>
        {hasHeader && (
          <Box
            data-testid="list-page-header"
            sx={{
              flexShrink: 0,
              p: 0,
              pb: 1.5,
              display: 'flex',
              gap: 1.25,
              flexWrap: 'nowrap',
              alignItems: 'center',
              whiteSpace: 'nowrap',
              '& .ant-input-affix-wrapper, & .ant-input, & .ant-select-selector, & .ant-picker': {
                height: CONTROL_HEIGHT,
              },
              '& .ant-btn': { height: CONTROL_HEIGHT, whiteSpace: 'nowrap', flexShrink: 0 },
            }}
          >
            <Box
              data-testid="list-page-filters"
              sx={{
                flex: 1,
                minWidth: 0,
                display: 'flex',
                gap: 1.25,
                flexWrap: 'nowrap',
                alignItems: 'center',
                overflowX: 'auto',
                '& > *': { flexShrink: 0 },
                // room for focus rings inside the clipped scroll area
                pt: '3px',
                mt: '-3px',
                pb: '3px',
                mb: '-3px',
                px: '3px',
                mx: '-3px',
                scrollbarWidth: 'none',
                '&::-webkit-scrollbar': { display: 'none' },
              }}
            >
              {filters}
            </Box>
            {actions && <Box sx={{ display: 'flex', gap: 1, flexShrink: 0, alignItems: 'center' }}>{actions}</Box>}
          </Box>
        )}
        {selectionBar && (
          <Box sx={{ flexShrink: 0, pb: 1.25 }}>
            {selectionBar}
          </Box>
        )}
        <Box sx={{ flex: 1, minHeight: 0 }}>
          {children}
        </Box>
      </Box>
    </Box>
  )
}
