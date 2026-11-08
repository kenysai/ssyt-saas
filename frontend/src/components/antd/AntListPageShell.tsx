import type { ReactNode } from 'react'
import { PageTitle } from '../PageTitle'

interface AntListPageShellProps {
  filters?: ReactNode
  actions?: ReactNode
  selectionBar?: ReactNode
  // Off for a list that is one tab of another page: the enclosing page owns the title.
  showTitle?: boolean
  children: ReactNode
}

// Same full-height list-page layout as ListPageShell, in plain flex so it does not drag
// the MUI Card/CardContent styling into a page that has already moved to antd:
// a page title, a fixed filter/actions row, an optional contextual bar and a table that fills the rest.
export function AntListPageShell({ filters, actions, selectionBar, showTitle = true, children }: AntListPageShellProps) {
  const hasHeader = filters || actions
  return (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }}>
      {showTitle && <PageTitle />}
      {hasHeader && (
        <div style={{ flexShrink: 0, display: 'flex', alignItems: 'center', gap: 12, paddingBottom: 12, whiteSpace: 'nowrap' }}>
          <div
            style={{
              flex: 1,
              minWidth: 0,
              display: 'flex',
              alignItems: 'center',
              gap: 10,
              overflowX: 'auto',
              scrollbarWidth: 'none',
            }}
          >
            {filters}
          </div>
          {actions && <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexShrink: 0 }}>{actions}</div>}
        </div>
      )}
      {selectionBar && <div style={{ flexShrink: 0, paddingBottom: 10 }}>{selectionBar}</div>}
      <div style={{ flex: 1, minHeight: 0 }}>{children}</div>
    </div>
  )
}
