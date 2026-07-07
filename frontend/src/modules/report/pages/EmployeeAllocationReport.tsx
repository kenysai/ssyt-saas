import { useState, useEffect } from 'react'
import {
  TextField,
  Grid,
  Typography,
  Chip,
  Box,
  Tooltip,
} from '@mui/material'
import { useTranslation } from 'react-i18next'
import { ReportLayout } from '../components/ReportLayout'
import { ReportTable } from '../components/ReportTable'
import { useExport } from '../components/useReport'

const REPORT_API = '/api'

interface EmployeeAllocation {
  employee_id: number
  employee_name: string
  employee_no: string
  department_name: string | null
  total_allocation: number
  project_count: number
  projects: Array<{ project_id: number; project_name: string; allocation: number }>
  is_valid: boolean
  month: string
}

interface ReportResponse {
  items: EmployeeAllocation[]
  total: number
  page: number
  page_size: number
  total_pages: number
}

export function EmployeeAllocationReport() {
  const { t } = useTranslation()
  const [month, setMonth] = useState(() => {
    const now = new Date()
    return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  })
  const [data, setData] = useState<ReportResponse | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const fetchData = async () => {
    if (!month) return
    setLoading(true)
    setError(null)
    try {
      const response = await fetch(`${REPORT_API}/reports/employee-allocation?month=${month}`)
      if (!response.ok) throw new Error(t('report.empAlloc.fetchFailed'))
      const result = await response.json()
      setData(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : t('report.empAlloc.fetchFailed'))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchData()
  }, [month])

  const handleExport = () => {
    exportReport('employee_allocation', format, { month }, true)
  }

  const columns = [
    { key: 'employee_no', label: t('report.empAlloc.col.employeeNo'), width: 100 },
    { key: 'employee_name', label: t('report.empAlloc.col.employeeName'), width: 120 },
    { key: 'department_name', label: t('report.empAlloc.col.department'), width: 120 },
    {
      key: 'total_allocation',
      label: t('report.empAlloc.col.allocation'),
      width: 80,
      align: 'center' as const,
      render: (value: number, row: EmployeeAllocation) => (
        <Tooltip title={row.is_valid ? t('report.empAlloc.tooltip.normal') : t('report.empAlloc.tooltip.abnormal')}>
          <Chip
            label={`${value}%`}
            size="small"
            color={value === 100 ? 'success' : value > 100 ? 'warning' : 'error'}
          />
        </Tooltip>
      ),
    },
    { key: 'project_count', label: t('report.empAlloc.col.projectCount'), width: 80, align: 'center' as const },
    {
      key: 'projects',
      label: t('report.empAlloc.col.projectDetail'),
      render: (projects: EmployeeAllocation['projects']) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
          {projects?.slice(0, 3).map((p) => (
            <Chip key={p.project_id} label={`${p.project_name}(${p.allocation}%)`} size="small" variant="outlined" />
          ))}
          {projects?.length > 3 && (
            <Chip label={`+${projects.length - 3}`} size="small" />
          )}
        </Box>
      ),
    },
  ]

  const filters = (
    <Grid container spacing={2} sx={{ alignItems: 'center' }}>
      <Grid size={{ xs: 12, sm: 4 }}>
        <TextField
          label={t('report.empAlloc.filter.month')}
          type="month"
          value={month}
          onChange={(e) => setMonth(e.target.value)}
          fullWidth
          slotProps={{ inputLabel: { shrink: true } }}
        />
      </Grid>
    </Grid>
  )

  const stats = data ? (
    <Box sx={{ mb: 2, display: 'flex', gap: 3 }}>
      <Typography variant="body2" color="text.secondary">
        {t('report.empAlloc.stat.totalCount')}: <strong>{data.total}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.empAlloc.stat.normalCount')}: <strong style={{ color: 'green' }}>{data.items.filter((i) => i.is_valid).length}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.empAlloc.stat.abnormalCount')}: <strong style={{ color: 'red' }}>{data.items.filter((i) => !i.is_valid).length}</strong>
      </Typography>
    </Box>
  ) : null

  return (
    <ReportLayout
      title={t('report.empAlloc.title')}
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
