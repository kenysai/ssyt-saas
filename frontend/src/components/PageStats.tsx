import type { ReactNode } from 'react'
import { Box, Text } from '@/ui'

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
        <Text key={item.label} variant="body2" color="text.secondary" component="div">
          {item.label}: <Box component="strong" sx={item.color ? { color: item.color } : undefined}>{item.value}</Box>
        </Text>
      ))}
    </Box>
  )
}
