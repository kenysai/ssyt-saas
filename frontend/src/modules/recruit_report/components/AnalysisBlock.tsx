import type { ReactNode } from 'react'
import { Button, Select, Spin } from 'antd'
import { DownloadOutlined } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { LoadErrorAlert } from '@/modules/recruit/components/LoadErrorAlert'
import { Box, Text } from '@/ui'

interface AnalysisBlockProps {
  title: string
  hint: string
  testId: string
  controls?: ReactNode
  onExport: () => void
  exporting: boolean
  loading: boolean
  failed: boolean
  onRetry: () => void
  children: ReactNode
}

// The outlined panel of one report: a hairline border around the card's content.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: 2, p: 2 } as const

// One report of the analysis tab: its own title, what it counts, its own controls, export button and states. A block
// that fails or is still loading does not hold up the others.
export function AnalysisBlock({ title, hint, testId, controls, onExport, exporting, loading, failed, onRetry, children }: AnalysisBlockProps) {
  const { t } = useTranslation()
  return (
    <Box sx={CARD} data-testid={testId}>
      <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap' }}>
        <Text variant="subtitle1" sx={{ fontWeight: 600 }}>{title}</Text>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
          {controls}
          <Button size="small" icon={exporting ? <Spin size="small" /> : <DownloadOutlined aria-hidden />} disabled={exporting} onClick={onExport}>
            {t('report.layout.export')}
          </Button>
        </Box>
      </Box>
      <Text variant="caption" color="text.secondary" component="div" sx={{ mb: 1.5 }}>{hint}</Text>
      {failed ? <LoadErrorAlert onRetry={onRetry} /> : loading ? <Text color="text.secondary">{t('common.message.loading')}</Text> : children}
    </Box>
  )
}

interface OptionSelectProps<V extends string> {
  label: string
  value: V
  options: { value: V; label: string }[]
  onChange: (value: V) => void
}

// A small choice box for what a block groups by (or filters on). It sits in the block's compact header row, as the
// MonthRangePicker does in a list page's toolbar: the name is on the control, not stacked above it.
export function OptionSelect<V extends string>({ label, value, options, onChange }: OptionSelectProps<V>) {
  return (
    <Select aria-label={label} value={value} onChange={(v: V) => onChange(v)} options={options} style={{ minWidth: 130 }} />
  )
}
