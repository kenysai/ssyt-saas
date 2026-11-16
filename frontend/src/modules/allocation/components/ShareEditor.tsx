import { useTranslation } from 'react-i18next'
import { Input } from 'antd'
import { Box, Text } from '@/ui'
import { sharesTotal, type ShareRow } from './shares'

interface ShareEditorProps {
  rows: ShareRow[]
  onChange: (key: number, pct: number) => void
}

export function ShareEditor({ rows, onChange }: ShareEditorProps) {
  const { t } = useTranslation()
  const total = sharesTotal(rows)
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
      <Text variant="body2" color="text.secondary">{t('allocation.shares.help')}</Text>
      {rows.map(r => (
        <Box key={r.key} sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <Text variant="body2" sx={{ flex: 1 }}>{r.label}</Text>
          <Input
            type="number"
            value={r.pct}
            min={1}
            max={100}
            suffix="%"
            onChange={(e) => onChange(r.key, Number(e.target.value))}
            style={{ width: 110 }}
          />
        </Box>
      ))}
      <Text variant="subtitle2" color={total === 100 ? 'text.primary' : 'error.main'} sx={{ textAlign: 'right' }}>
        {t('allocation.shares.total', { total })}
      </Text>
    </Box>
  )
}
