import type { ReactNode } from 'react'
import { Button } from 'antd'
import { CloseOutlined } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'

interface AntSelectionBarProps {
  count: number
  onClear: () => void
  children: ReactNode
}

// The contextual bar shown above the table once rows are selected — the antd twin of
// SelectionBar, kept to the same gradient/geometry so the two look alike while both exist.
export function AntSelectionBar({ count, onClear, children }: AntSelectionBarProps) {
  const { t } = useTranslation()
  if (count <= 0) return null

  return (
    <div
      role="region"
      aria-label={t('common.batch.selectedCount', { count })}
      style={{
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'space-between',
        gap: 12,
        padding: '6px 12px',
        minHeight: 40,
        borderRadius: 12,
        background: 'linear-gradient(90deg, rgba(79, 70, 229, 0.08) 0%, rgba(124, 58, 237, 0.05) 100%)',
        border: '1px solid rgba(79, 70, 229, 0.22)',
        boxShadow: 'inset 0 1px 0 rgba(255, 255, 255, 0.6), 0 1px 2px rgba(79, 70, 229, 0.06)',
        whiteSpace: 'nowrap',
      }}
    >
      <div style={{ display: 'flex', alignItems: 'center', gap: 10, minWidth: 0 }}>
        <span
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            minWidth: 22,
            height: 22,
            padding: '0 6px',
            borderRadius: 6,
            background: '#4F46E5',
            color: '#fff',
            fontSize: 12,
            fontWeight: 600,
            fontVariantNumeric: 'tabular-nums',
            lineHeight: 1,
          }}
        >
          {count}
        </span>
        <span style={{ fontSize: 13, fontWeight: 600, color: '#4338CA', fontVariantNumeric: 'tabular-nums' }}>
          {t('common.batch.selectedCount', { count })}
        </span>
        <Button type="text" size="small" icon={<CloseOutlined />} onClick={onClear} style={{ color: '#71717A' }}>
          {t('common.batch.clearSelection')}
        </Button>
      </div>
      <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexShrink: 0 }}>{children}</div>
    </div>
  )
}
