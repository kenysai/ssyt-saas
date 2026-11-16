import type { ReactNode } from 'react'
import { Button } from 'antd'
import { CloseOutlined } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { Box, Text } from '@/ui'
import palette from '@/theme/palette'

interface SelectionBarProps {
  count: number
  onClear: () => void
  children: ReactNode
}

// Compact single-line contextual toolbar shown above the table when 1+ rows are selected.
export function SelectionBar({ count, onClear, children }: SelectionBarProps) {
  const { t } = useTranslation()
  if (count <= 0) return null

  return (
    <Box
      role="region"
      aria-label={t('common.batch.selectedCount', { count })}
      sx={{
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'space-between',
        gap: 1.5,
        px: 1.5,
        py: 0.75,
        minHeight: 40,
        borderRadius: '12px',
        background: 'linear-gradient(90deg, rgba(79, 70, 229, 0.08) 0%, rgba(124, 58, 237, 0.05) 100%)',
        border: '1px solid rgba(79, 70, 229, 0.22)',
        boxShadow: 'inset 0 1px 0 rgba(255, 255, 255, 0.6), 0 1px 2px rgba(79, 70, 229, 0.06)',
        flexWrap: 'nowrap',
        whiteSpace: 'nowrap',
        animation: 'selectionBarEnter 160ms cubic-bezier(0.22, 1, 0.36, 1)',
        '@keyframes selectionBarEnter': {
          from: { opacity: 0, transform: 'translateY(-4px)' },
          to: { opacity: 1, transform: 'translateY(0)' },
        },
        '@media (prefers-reduced-motion: reduce)': {
          animation: 'none',
        },
      }}
    >
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, minWidth: 0 }}>
        <Box
          component="span"
          sx={{
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            minWidth: 22,
            height: 22,
            px: 0.75,
            borderRadius: '6px',
            bgcolor: 'primary.main',
            color: 'primary.contrastText',
            fontSize: '0.75rem',
            fontWeight: 600,
            fontVariantNumeric: 'tabular-nums',
            lineHeight: 1,
          }}
        >
          {count}
        </Box>
        <Text variant="body2" sx={{ fontWeight: 600, color: 'primary.dark', fontVariantNumeric: 'tabular-nums' }}>
          {t('common.batch.selectedCount', { count })}
        </Text>
        <Button
          type="text"
          size="small"
          icon={<CloseOutlined aria-hidden />}
          aria-label={t('common.batch.clearSelection')}
          onClick={onClear}
          style={{ color: palette.text.secondary, minWidth: 'auto', paddingInline: 8, height: 28 }}
        >
          {t('common.batch.clearSelection')}
        </Button>
      </Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexShrink: 0, '& .ant-btn': { height: 32 } }}>
        {children}
      </Box>
    </Box>
  )
}
