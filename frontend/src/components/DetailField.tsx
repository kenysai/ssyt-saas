import type { ReactNode } from 'react'
import { Box, Text } from '@/ui'

// One "label  value" row inside a DetailSection; an empty value shows a dash.
export function DetailField({ label, children }: { label: string; children?: ReactNode }) {
  const empty = children == null || children === '' || children === false
  return (
    <Box
      sx={{
        display: 'flex',
        gap: 2,
        py: 1,
        px: 0.5,
        borderRadius: 1,
        alignItems: 'baseline',
        borderBottom: '1px solid',
        borderColor: 'grey.100',
        transition: 'background-color 120ms',
        '&:hover': { bgcolor: 'grey.50' },
        '&:last-child': { borderBottom: 0 },
      }}
    >
      <Text variant="body2" color="text.secondary" sx={{ width: 96, flexShrink: 0 }}>{label}</Text>
      <Text
        variant="body2"
        component="div"
        color={empty ? 'text.disabled' : 'text.primary'}
        sx={{ flex: 1, minWidth: 0, wordBreak: 'break-word', fontVariantNumeric: 'tabular-nums' }}
      >
        {empty ? '—' : children}
      </Text>
    </Box>
  )
}
