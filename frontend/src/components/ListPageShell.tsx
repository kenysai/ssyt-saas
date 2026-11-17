import type { ReactNode } from 'react'
import { Box } from '@/ui'
import { FilterBar } from './antd/FilterBar'

interface ListPageShellProps {
  filters?: ReactNode // filter/search row, rendered in a fixed header area
  actions?: ReactNode // page-level action buttons, right-aligned in the same header row
  selectionBar?: ReactNode // optional contextual batch-action bar shown when rows are selected
  children: ReactNode // the table (fills remaining height)
}

// Standard full-screen list-page layout: a column-flex root that fills the
// viewport below the top bar, an optional fixed filter/actions row and a flexible
// table area. It adds no padding of its own (the layout's panel does). Replaces the root+Card+inner-Box chain that
// was duplicated across the list pages, so they share one height strategy.
// The page is named by the AppBar breadcrumb (see resolveNav); the panel opens on the filter row.
export function ListPageShell({ filters, actions, selectionBar, children }: ListPageShellProps) {
  const hasHeader = filters || actions
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>
      {/* not clipped (overflow visible): its edge is the content edge now, so a clip would cut focus rings and shadows of the controls at the edge */}
      <Box sx={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column', overflow: 'visible' }}>
        {/* the strip is FilterBar's, so this shell and the toolbar row (and the antd shell) cannot drift apart */}
        {hasHeader && <FilterBar filters={filters} actions={actions} />}
        {selectionBar && (
          // A page passes its <SelectionBar> element whether or not rows are selected, and the bar renders nothing at
          // zero; without :empty this wrapper kept its 10px of padding and pushed the table down on those pages only.
          <Box sx={{ flexShrink: 0, pb: 1.25, '&:empty': { display: 'none' } }}>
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
