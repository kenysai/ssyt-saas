import { useState, useEffect } from 'react'
import {
  TextField,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Grid,
  Typography,
  Box,
  Chip,
} from '@mui/material'
import { useTranslation } from 'react-i18next'
import { ReportLayout } from '../components/ReportLayout'
import { ReportTable } from '../components/ReportTable'
import { useExport } from '../components/useReport'

const REPORT_API = '/api'

interface MonthlyTrendPoint {
  month: string
  value: number
  label?: string
}

interface MonthlyTrendData {
  metric: string
  data: MonthlyTrendPoint[]
  total: number
  average: number
  trend: string
}

export function MonthlyTrendReport() {
  const { t } = useTranslation()
  const now = new Date()
  const sixMonthsAgo = new Date(now.getFullYear(), now.getMonth() - 5, 1)

  const metricOptions = [
    { value: 'active_employees', label: t('report.trend.metric.active_employees') },
    { value: 'active_projects', label: t('report.trend.metric.active_projects') },
    { value: 'new_candidates', label: t('report.trend.metric.new_candidates') },
    { value: 'hired_count', label: t('report.trend.metric.hired_count') },
    { value: 'allocation_issues', label: t('report.trend.metric.allocation_issues') },
  ]

  const [metric, setMetric] = useState('active_employees')
  const [startMonth, setStartMonth] = useState(
    `${sixMonthsAgo.getFullYear()}-${String(sixMonthsAgo.getMonth() + 1).padStart(2, '0')}`
  )
  const [endMonth, setEndMonth] = useState(
    `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  )
  const [data, setData] = useState<MonthlyTrendData | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const fetchData = async () => {
    if (!metric || !startMonth || !endMonth) return
    setLoading(true)
    setError(null)
    try {
      const url = new URL(`${REPORT_API}/reports/monthly-trend`, window.location.origin)
      url.searchParams.append('metric', metric)
      url.searchParams.append('start_month', startMonth)
      url.searchParams.append('end_month', endMonth)
      const response = await fetch(url.toString())
      if (!response.ok) throw new Error(t('report.trend.fetchFailed'))
      const result = await response.json()
      setData(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : t('report.trend.fetchFailed'))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchData()
  }, [metric, startMonth, endMonth])

  const handleExport = () => {
    exportReport('monthly_trend', format, { metric, start_month: startMonth, end_month: endMonth }, false)
  }

  const columns = [
    {
      key: 'month',
      label: t('report.trend.col.month'),
      width: 120,
      render: (value: string) => {
        const [year, month] = value.split('-')
        return t('report.trend.monthFormat', { year, month: parseInt(month) })
      },
    },
    {
      key: 'value',
      label: t('report.trend.col.value'),
      width: 100,
      align: 'center' as const,
      render: (value: number) => value.toLocaleString(),
    },
    {
      key: 'label',
      label: t('report.trend.col.notes'),
      render: (value?: string) => value || '-',
    },
  ]

  const filters = (
    <Grid container spacing={2} sx={{ alignItems: 'center' }}>
      <Grid size={{ xs: 12, sm: 3 }}>
        <FormControl fullWidth>
          <InputLabel>{t('report.trend.filter.metric')}</InputLabel>
          <Select value={metric} label={t('report.trend.filter.metric')} onChange={(e) => setMetric(e.target.value)}>
            {metricOptions.map((opt) => (
              <MenuItem key={opt.value} value={opt.value}>
                {opt.label}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Grid>
      <Grid size={{ xs: 12, sm: 3 }}>
        <TextField
          label={t('report.trend.filter.startMonth')}
          type="month"
          value={startMonth}
          onChange={(e) => setStartMonth(e.target.value)}
          fullWidth
          slotProps={{ inputLabel: { shrink: true } }}
        />
      </Grid>
      <Grid size={{ xs: 12, sm: 3 }}>
        <TextField
          label={t('report.trend.filter.endMonth')}
          type="month"
          value={endMonth}
          onChange={(e) => setEndMonth(e.target.value)}
          fullWidth
          slotProps={{ inputLabel: { shrink: true } }}
        />
      </Grid>
    </Grid>
  )

  const stats = data ? (
    <Box sx={{ mb: 2, display: 'flex', gap: 3, alignItems: 'center' }}>
      <Typography variant="body2" color="text.secondary">
        {t('report.trend.stat.total')}: <strong>{data.total.toLocaleString()}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.trend.stat.average')}: <strong>{data.average.toFixed(1)}</strong>
      </Typography>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
        <Typography variant="body2" color="text.secondary">
          {t('report.trend.stat.trend')}:
        </Typography>
        <Chip
          label={
            data.trend === 'up'
              ? t('report.trend.trendValue.up')
              : data.trend === 'down'
              ? t('report.trend.trendValue.down')
              : t('report.trend.trendValue.stable')
          }
          size="small"
          color={data.trend === 'up' ? 'success' : data.trend === 'down' ? 'error' : 'default'}
        />
      </Box>
    </Box>
  ) : null

  return (
    <ReportLayout
      title={t('report.trend.title')}
      filters={filters}
      onRefresh={fetchData}
      onExport={handleExport}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      loading={loading}
      error={error}
    >
      {stats}
      <ReportTable columns={columns} data={data?.data || []} />
    </ReportLayout>
  )
}
