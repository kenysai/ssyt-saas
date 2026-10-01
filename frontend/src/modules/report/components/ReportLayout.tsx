import { ReactNode } from 'react'
import {
  Box,
  Typography,
  Card,
  CardContent,
  Button,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  CircularProgress,
  Alert,
} from '@mui/material'
import { Download as DownloadIcon, Refresh as RefreshIcon } from '@mui/icons-material'
import { useTranslation } from 'react-i18next'

interface ReportLayoutProps {
  title: string
  children: ReactNode
  filters?: ReactNode
  onRefresh?: () => void
  onExport?: () => void
  exportLoading?: boolean
  exportFormat?: 'xlsx' | 'csv'
  onFormatChange?: (format: 'xlsx' | 'csv') => void
  loading?: boolean
  error?: string | null
}

export function ReportLayout({
  title,
  children,
  filters,
  onRefresh,
  onExport,
  exportLoading,
  exportFormat = 'xlsx',
  onFormatChange,
  loading,
  error,
}: ReportLayoutProps) {
  const { t } = useTranslation()

  return (
    <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column' }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
        <Typography variant="h6">{title}</Typography>
        <Box sx={{ display: 'flex', gap: 1, alignItems: 'center' }}>
          {onFormatChange && (
            <FormControl size="small" sx={{ minWidth: 100 }}>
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
          {onRefresh && (
            <Button startIcon={<RefreshIcon />} onClick={onRefresh}>
              {t('common.action.refresh')}
            </Button>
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
        </Box>
      </Box>

      {filters && <Card sx={{ mb: 2, border: 'none', boxShadow: 'none' }}><CardContent>{filters}</CardContent></Card>}

      {error && <Alert severity="error" sx={{ mb: 2 }}>{error}</Alert>}

      <Card sx={{ flex: 1, overflow: 'hidden', display: 'flex', flexDirection: 'column', border: 'none', boxShadow: 'none' }}>
        <CardContent sx={{ flex: 1, overflow: 'auto', minHeight: 0, p: 2, '&:last-child': { pb: 2 } }}>
          {loading ? (
            <Box sx={{ display: 'flex', justifyContent: 'center', py: 4 }}>
              <CircularProgress />
            </Box>
          ) : (
            children
          )}
        </CardContent>
      </Card>
    </Box>
  )
}
