import type { ReactNode } from 'react'
import { FilterBar } from './FilterBar'

interface AntListPageShellProps {
  filters?: ReactNode
  actions?: ReactNode
  selectionBar?: ReactNode
  children: ReactNode
}

// Same full-height list-page layout as ListPageShell, and the same FilterBar inside it: a page keeps the shell its
// table needs, never a strip of its own.
// The page is named by the AppBar breadcrumb (see resolveNav); the panel opens on the filter row.
export function AntListPageShell({ filters, actions, selectionBar, children }: AntListPageShellProps) {
  const hasHeader = filters || actions
  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }}>
      {hasHeader && <FilterBar filters={filters} actions={actions} />}
      {selectionBar && <div style={{ flexShrink: 0, paddingBottom: 10 }}>{selectionBar}</div>}
      <div style={{ flex: 1, minHeight: 0 }}>{children}</div>
    </div>
  )
}
