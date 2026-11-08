import type { ReactNode } from 'react'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

// The colour of a number is a meaning, not a hue: a page says "this is bad", not "this is red".
export type StatColor = 'primary' | 'secondary' | 'success' | 'warning' | 'error' | 'info'

interface PageStatItem {
  label: string
  value: ReactNode
  color?: StatColor
}

// One-line summary above a table: "label: value" pairs.
export function PageStats({ items }: { items: PageStatItem[] }) {
  return (
    <Box sx={{ display: 'flex', gap: 3, alignItems: 'center', flexWrap: 'wrap' }}>
      {items.map((item) => (
        <Text key={item.label} variant="body2" color="text.secondary" component="div">
          {item.label}: <Box component="strong" sx={item.color ? { color: palette[item.color].text } : undefined}>{item.value}</Box>
        </Text>
      ))}
    </Box>
  )
}
