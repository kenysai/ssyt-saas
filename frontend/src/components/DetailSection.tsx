import type { ReactNode } from 'react'
import { Box, Typography } from '@mui/material'

// A titled group inside a DetailDrawer.
export function DetailSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Box component="section" sx={{ mb: 3, '&:last-child': { mb: 0 } }}>
      <Typography
        variant="caption"
        component="h3"
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: 1,
          mb: 1,
          fontWeight: 600,
          letterSpacing: '0.04em',
          textTransform: 'uppercase',
          color: 'text.secondary',
          '&::before': {
            content: '""',
            display: 'inline-block',
            width: 3,
            height: 12,
            borderRadius: 1,
            bgcolor: 'primary.main',
            flexShrink: 0,
          },
        }}
      >
        {title}
      </Typography>
      {children}
    </Box>
  )
}
