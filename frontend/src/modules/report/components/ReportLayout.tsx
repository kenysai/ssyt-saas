import type { ReactNode } from 'react'
import { Alert, Box, Button, CircularProgress, FormControl, IconButton, InputLabel, MenuItem, Select, Tooltip } from '@mui/material'
import { Download as DownloadIcon, Refresh as RefreshIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'
import { CONTROL_HEIGHT, ListPageShell } from '@/components'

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
              <IconButton size="small" onClick={onRefresh} aria-label={t('common.action.refresh')}>
                <RefreshIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
          {onFormatChange && (
            <FormControl size="small" sx={{ minWidth: 100, '& .MuiOutlinedInput-root': { height: CONTROL_HEIGHT } }}>
              <InputLabel>{t('report.layout.format')}</InputLabel>
              <Select
                value={exportFormat}
                label={t('report.layout.format')}
                onChange={(e) => onFormatChange(e.target.value as 'xlsx' | 'csv')}
              >
                <MenuItem value="xlsx">Excel</MenuItem>
                <MenuItem value="csv">CSV</MenuItem>
              </Select>
            </FormControl>
          )}
          {onExport && (
            <Button
              variant="outlined"
              startIcon={exportLoading ? <CircularProgress size={16} /> : <DownloadIcon />}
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
        {error && <Alert severity="error" sx={{ mb: 2, flexShrink: 0 }}>{error}</Alert>}
        {summary && <Box sx={{ flexShrink: 0, mb: 2 }}>{summary}</Box>}
        <Box sx={{ flex: 1, minHeight: 280 }}>{children}</Box>
      </Box>
    </ListPageShell>
  )
}
