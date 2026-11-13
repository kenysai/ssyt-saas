import type { ReactNode } from 'react'
import { Alert, Button, Spin, Tooltip } from 'antd'
import { DownloadOutlined, ReloadOutlined } from '@ant-design/icons'
import { useTranslation } from 'react-i18next'
import { ListPageShell } from '@/components'
import { FilterSelect } from '@/components/antd/FilterControls'
import { Box } from '@/ui'

interface ReportLayoutProps {
  children: ReactNode // the table; fills the remaining height
  filters?: ReactNode
  summary?: ReactNode // fixed block above the table (stats, AI insight)
  onRefresh?: () => void
  onExport?: () => void
  exportLoading?: boolean
  exportFormat?: 'xlsx' | 'csv'
  onFormatChange?: (format: 'xlsx' | 'csv') => void
  error?: string | null
}

const FORMAT_OPTIONS = [
  { value: 'xlsx', label: 'Excel' },
  { value: 'csv', label: 'CSV' },
]

// Report pages use the same shell as the list pages: filters left, actions right
// (refresh text -> export outlined), table filling the rest of the viewport.
// The page title lives in the AppBar breadcrumb, not here.
export function ReportLayout({
  children,
  filters,
  summary,
  onRefresh,
  onExport,
  exportLoading,
  exportFormat = 'xlsx',
  onFormatChange,
  error,
}: ReportLayoutProps) {
  const { t } = useTranslation()

  return (
    <ListPageShell
      filters={filters}
      actions={
        <>
          {onRefresh && (
            <Tooltip title={t('common.action.refresh')}>
              <Button size="small" type="text" onClick={onRefresh} aria-label={t('common.action.refresh')} icon={<ReloadOutlined aria-hidden />} />
            </Tooltip>
          )}
          {onFormatChange && (
            // The toolbar row has one control height; the name is on the control, like the month range beside it.
            <FilterSelect
              label={t('report.layout.format')}
              value={exportFormat}
              onChange={(v: 'xlsx' | 'csv') => onFormatChange(v)}
              options={FORMAT_OPTIONS}
              style={{ minWidth: 100 }}
            />
          )}
          {onExport && (
            <Button
              icon={exportLoading ? <Spin size="small" /> : <DownloadOutlined aria-hidden />}
              onClick={onExport}
              disabled={exportLoading}
            >
              {exportLoading ? t('report.layout.exporting') : t('report.layout.export')}
            </Button>
          )}
        </>
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', overflow: 'auto' }}>
        {error && <Box sx={{ mb: 2, flexShrink: 0 }}><Alert type="error" showIcon title={error} /></Box>}
        {summary && <Box sx={{ flexShrink: 0, mb: 2 }}>{summary}</Box>}
        <Box sx={{ flex: 1, minHeight: 280 }}>{children}</Box>
      </Box>
    </ListPageShell>
  )
}
