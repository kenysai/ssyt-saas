import type { ReactNode } from 'react'
import { Box, Typography } from '@mui/material'

interface PageStatItem {
  label: string
  value: ReactNode
  color?: string
}

// One-line summary above a table: "label: value" pairs.
export function PageStats({ items }: { items: PageStatItem[] }) {
  return (
    <Box sx={{ display: 'flex', gap: 3, alignItems: 'center', flexWrap: 'wrap' }}>
      {items.map((item) => (
        <Typography key={item.label} variant="body2" color="text.secondary" component="div">
          {item.label}: <Box component="strong" sx={item.color ? { color: item.color } : undefined}>{item.value}</Box>
        </Typography>
      ))}
    </Box>
  )
}
