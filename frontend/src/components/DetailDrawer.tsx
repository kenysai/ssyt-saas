import type { ReactNode } from 'react'
import { Box, CircularProgress, Drawer, IconButton, Typography } from '@mui/material'
import { Close as CloseIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'

// Drawer widths on desktop; on a phone the drawer is always full width.
const WIDTHS = { sm: 420, md: 560, lg: 720, xl: 1080 }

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
  return (
    <Drawer
      anchor="right"
      open={open}
      onClose={onClose}
      slotProps={{
        paper: {
          role: 'dialog',
          'aria-label': title,
          sx: {
            width: { xs: '100%', sm: WIDTHS[size] },
            maxWidth: '100%',
            borderLeft: '1px solid',
            borderColor: 'divider',
            boxShadow: '-12px 0 32px -8px rgba(24, 24, 27, 0.12)',
          },
        },
      }}
    >
      <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0 }}>
        <Box
          sx={{
            display: 'flex',
            alignItems: 'center',
            gap: 1,
            px: 2.5,
            py: 1.5,
            bgcolor: 'grey.50',
            borderBottom: '1px solid',
            borderColor: 'divider',
            flexShrink: 0,
          }}
        >
          <Typography variant="h5" component="h2" noWrap sx={{ flex: 1, minWidth: 0, fontWeight: 600 }}>{title}</Typography>
          {actions}
          <IconButton size="small" onClick={onClose} aria-label={t('common.action.close')}><CloseIcon fontSize="small" /></IconButton>
        </Box>
        <Box sx={{ flex: 1, minHeight: 0, overflow: 'auto', px: 2.5, py: 2.5 }}>
          {loading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 4 }}><CircularProgress /></Box>
          ) : children}
        </Box>
        {footer && (
          <Box
            sx={{
              display: 'flex',
              justifyContent: 'flex-end',
              gap: 1,
              px: 2.5,
              py: 1.5,
              bgcolor: 'grey.50',
              borderTop: '1px solid',
              borderColor: 'divider',
              flexShrink: 0,
            }}
          >
            {footer}
          </Box>
        )}
      </Box>
    </Drawer>
  )
}
