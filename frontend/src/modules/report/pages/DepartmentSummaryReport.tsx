import { useState, useEffect } from 'react'
import { Typography, Box } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { ReportLayout } from '../components/ReportLayout'
import { ReportTable } from '../components/ReportTable'
import { useExport } from '../components/useReport'

const REPORT_API = '/api'

interface DepartmentSummary {
  department_id: number
  department_name: string
  depth: number
  employee_count: number
  active_project_count: number
  total_allocation: number
  avg_allocation: number
}

interface ReportResponse {
  items: DepartmentSummary[]
  total: number
  page: number
  page_size: number
  total_pages: number
}

export function DepartmentSummaryReport() {
  const { t } = useTranslation()
  const [data, setData] = useState<ReportResponse | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const fetchData = async () => {
    setLoading(true)
    setError(null)
    try {
      const response = await fetch(`${REPORT_API}/reports/department-summary`)
      if (!response.ok) throw new Error(t('report.dept.fetchFailed'))
      const result = await response.json()
      setData(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : t('report.dept.fetchFailed'))
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchData()
  }, [])

  const handleExport = () => {
    exportReport('department_summary', format, {}, false)
  }

  const columns = [
    {
      key: 'department_name',
      label: t('report.dept.col.deptName'),
      width: 150,
      render: (value: string, row: DepartmentSummary) => (
        <Box sx={{ pl: row.depth * 2 }}>{value}</Box>
      ),
    },
    {
      key: 'employee_count',
      label: t('report.dept.col.employeeCount'),
      width: 100,
      align: 'center' as const,
    },
    {
      key: 'active_project_count',
      label: t('report.dept.col.activeProjectCount'),
      width: 100,
      align: 'center' as const,
    },
    {
      key: 'total_allocation',
      label: t('report.dept.col.totalAllocation'),
      width: 100,
      align: 'center' as const,
      render: (value: number) => `${value}%`,
    },
    {
      key: 'avg_allocation',
      label: t('report.dept.col.avgAllocation'),
      width: 100,
      align: 'center' as const,
      render: (value: number) => `${value.toFixed(1)}%`,
    },
  ]

  const stats = data ? (
    <Box sx={{ mb: 2, display: 'flex', gap: 3 }}>
      <Typography variant="body2" color="text.secondary">
        {t('report.dept.stat.totalDepts')}: <strong>{data.total}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.dept.stat.totalEmployees')}: <strong>{data.items.reduce((sum, d) => sum + d.employee_count, 0)}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        {t('report.dept.stat.totalProjects')}: <strong>{data.items.reduce((sum, d) => sum + d.active_project_count, 0)}</strong>
      </Typography>
    </Box>
  ) : null

  return (
    <ReportLayout
      title={t('report.dept.title')}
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
