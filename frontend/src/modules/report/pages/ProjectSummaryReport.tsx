import { useState, useEffect } from 'react'
import {
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Grid,
  Typography,
  Box,
} from '@mui/material'
import { useTranslation } from 'react-i18next'
import { ReportLayout } from '../components/ReportLayout'
import { ReportTable, renderStatus } from '../components/ReportTable'
import { useExport } from '../components/useReport'

const REPORT_API = '/api'

interface ProjectSummary {
  project_id: number
  project_name: string
  project_code: string | null
  client_name: string
  status: string
  phase: string | null
  owner_name: string | null
  start_date: string | null
  end_date: string | null
  contract_amount: number | null
  employee_count: number
  total_allocation: number
}

interface ReportResponse {
  items: ProjectSummary[]
  total: number
  page: number
  page_size: number
  total_pages: number
}

export function ProjectSummaryReport() {
  const { t } = useTranslation()
  const [status, setStatus] = useState('')
  const [data, setData] = useState<ReportResponse | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const statusOptions = [
    { value: '', label: t('report.project.statusOption.all') },
    { value: 'pending', label: t('report.project.statusOption.pending') },
    { value: 'active', label: t('report.project.statusOption.active') },
    { value: 'completed', label: t('report.project.statusOption.completed') },
    { value: 'cancelled', label: t('report.project.statusOption.cancelled') },
    { value: 'on_hold', label: t('report.project.statusOption.on_hold') },
  ]

  const fetchData = async () => {
    setLoading(true)
    setError(null)
    try {
      const url = new URL(`${REPORT_API}/reports/project-summary`, window.location.origin)
      if (status) url.searchParams.append('status', status)
      const response = await fetch(url.toString())
      if (!response.ok) throw new Error(t('report.project.fetchFailed'))
      const result = await response.json()
      setData(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : t('report.project.fetchFailed'))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchData()
  }, [status])

  const handleExport = () => {
    const filters: Record<string, unknown> = {}
    if (status) filters.status = status
    exportReport('project_summary', format, filters, true)
  }

  const columns = [
    { key: 'project_code', label: t('report.project.col.projectCode'), width: 100 },
    { key: 'project_name', label: t('report.project.col.projectName'), width: 150 },
    { key: 'client_name', label: t('report.project.col.client'), width: 120 },
    {
      key: 'status',
      label: t('report.project.col.status'),
      width: 80,
      align: 'center' as const,
      render: (value: string) => renderStatus(value, t),
    },
    { key: 'phase', label: t('report.project.col.phase'), width: 80 },
    { key: 'owner_name', label: t('report.project.col.owner'), width: 100 },
    {
      key: 'start_date',
      label: t('report.project.col.startDate'),
      width: 100,
      render: (value: string | null) => value || '-',
    },
    {
      key: 'end_date',
      label: t('report.project.col.endDate'),
      width: 100,
      render: (value: string | null) => value || '-',
    },
    {
      key: 'contract_amount',
      label: t('report.project.col.contractAmount'),
      width: 100,
      align: 'right' as const,
      render: (value: number | null) => (value ? `¥${value.toLocaleString()}` : '-'),
    },
    { key: 'employee_count', label: t('report.project.col.employeeCount'), width: 80, align: 'center' as const },
    {
      key: 'total_allocation',
      label: t('report.project.col.totalAllocation'),
      width: 80,
      align: 'center' as const,
      render: (value: number) => `${value}%`,
    },
  ]

  const filters = (
    <Grid container spacing={2} sx={{ alignItems: 'center' }}>
      <Grid size={{ xs: 12, sm: 4 }}>
        <FormControl fullWidth>
          <InputLabel>{t('report.project.col.status')}</InputLabel>
          <Select value={status} label={t('report.project.col.status')} onChange={(e) => setStatus(e.target.value)}>
            {statusOptions.map((opt) => (
              <MenuItem key={opt.value} value={opt.value}>
                {opt.label}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      </Grid>
    </Grid>
  )

  const stats = data ? (
    <Box sx={{ mb: 2, display: 'flex', gap: 3 }}>
      <Typography variant="body2" color="text.secondary">
        {t('report.project.stat.totalProjects')}: <strong>{data.total}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.project.stat.totalEmployees')}: <strong>{data.items.reduce((sum, p) => sum + p.employee_count, 0)}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.project.stat.totalContract')}: <strong>¥{data.items.reduce((sum, p) => sum + (p.contract_amount || 0), 0).toLocaleString()}</strong>
      </Typography>
    </Box>
  ) : null

  return (
    <ReportLayout
      title={t('report.project.title')}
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
      <ReportTable columns={columns} data={data?.items || []} />
    </ReportLayout>
  )
}
