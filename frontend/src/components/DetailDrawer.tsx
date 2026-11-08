import { useEffect, useId, useState, type ReactNode } from 'react'
import { Drawer, Spin } from 'antd'
import { useTranslation } from 'react-i18next'
import { Box } from '@/ui'

// Drawer widths on desktop; on a phone the drawer is always full width.
const WIDTHS = { sm: 420, md: 560, lg: 720, xl: 1080 }

// antd layers share one focus lock, MUI layers use their own stack, so an antd drawer keeps pulling
// focus back out of an MUI dialog opened on top of it (its fields cannot be reached). While such a
// dialog is open the drawer drops its lock; the antd layers still hold their own.
// TODO(antd-migration): drop this once the last MUI dialog is migrated.
const isAnyMuiLayerAbove = () => document.querySelector('.MuiModal-root, .MuiPopover-root') !== null

function useMuiLayerAbove() {
  const [above, setAbove] = useState(false)
  useEffect(() => {
    const sync = () => setAbove(isAnyMuiLayerAbove())
    sync()
    const observer = new MutationObserver(sync)
    // MUI portals attach straight to the body, so watching its children is enough (and a subtree
    // observer would run on every cell the tables re-render).
    observer.observe(document.body, { childList: true })
    return () => observer.disconnect()
  }, [])
  return above
}

interface DetailDrawerProps {
  open: boolean
  onClose: () => void
  title: string
  size?: keyof typeof WIDTHS
  // Buttons in the header, left of the close button.
  actions?: ReactNode
  // Pinned bar under the scrolling content, for the actions of the whole drawer.
  footer?: ReactNode
  loading?: boolean
  children: ReactNode
}

// Right-hand drawer for viewing one record: a fixed header (title, actions, close button),
// scrolling content, an optional pinned footer.
export function DetailDrawer({ open, onClose, title, size = 'md', actions, footer, loading, children }: DetailDrawerProps) {
  const { t } = useTranslation()
  // The id of the heading has to be ours: antd derives it from its own useId, which hands the same
  // id to every component in a test build, so `aria-labelledby` would resolve to some other element
  // (a filter input) and the drawer would have no accessible name.
  const titleId = useId()
  const muiLayerAbove = useMuiLayerAbove()
  return (
    <Drawer
      open={open}
      onClose={onClose}
      focusable={{ trap: !muiLayerAbove }}
      rootClassName="detail-drawer"
      title={<span id={titleId}>{title}</span>}
      aria-labelledby={titleId}
      size={`min(${WIDTHS[size]}px, 100vw)`}
      extra={actions}
      styles={{ body: { padding: 20 }, header: { marginBottom: 0 }, footer: footer ? { padding: 12 } : undefined }}
      footer={footer}
    >
      {loading ? (
        <Box role="progressbar" aria-label={t('common.label.loading')} sx={{ display: 'flex', justifyContent: 'center', py: 4 }}>
          <Spin />
        </Box>
      ) : (
        children
      )}
    </Drawer>
  )
}
