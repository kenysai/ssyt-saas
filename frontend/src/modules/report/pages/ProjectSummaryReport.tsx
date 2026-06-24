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

const statusOptions = [
  { value: '', label: '全部' },
  { value: 'pending', label: '待定' },
  { value: 'active', label: '活跃' },
  { value: 'completed', label: '已完成' },
  { value: 'cancelled', label: '已取消' },
  { value: 'on_hold', label: '暂停' },
]

export function ProjectSummaryReport() {
  const [status, setStatus] = useState('')
  const [data, setData] = useState<ReportResponse | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const fetchData = async () => {
    setLoading(true)
    setError(null)
    try {
      const url = new URL(`${REPORT_API}/reports/project-summary`, window.location.origin)
      if (status) url.searchParams.append('status', status)
      const response = await fetch(url.toString())
      if (!response.ok) throw new Error('获取数据失败')
      const result = await response.json()
      setData(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : '获取数据失败')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    fetchData()
  }, [status])

  const handleExport = () => {
    const filters: Record<string, any> = {}
    if (status) filters.status = status
    exportReport('project_summary', format, filters, true)
  }

  const columns = [
    { key: 'project_code', label: '项目代码', width: 100 },
    { key: 'project_name', label: '项目名称', width: 150 },
    { key: 'client_name', label: '客户', width: 120 },
    {
      key: 'status',
      label: '状态',
      width: 80,
      align: 'center' as const,
      render: (value: string) => renderStatus(value),
    },
    { key: 'phase', label: '阶段', width: 80 },
    { key: 'owner_name', label: '负责人', width: 100 },
    {
      key: 'start_date',
      label: '开始日期',
      width: 100,
      render: (value: string | null) => value || '-',
    },
    {
      key: 'end_date',
      label: '结束日期',
      width: 100,
      render: (value: string | null) => value || '-',
    },
    {
      key: 'contract_amount',
      label: '合同金额',
      width: 100,
      align: 'right' as const,
      render: (value: number | null) => (value ? `¥${value.toLocaleString()}` : '-'),
    },
    { key: 'employee_count', label: '员工数', width: 80, align: 'center' as const },
    {
      key: 'total_allocation',
      label: '总分配率',
      width: 80,
      align: 'center' as const,
      render: (value: number) => `${value}%`,
    },
  ]

  const filters = (
    <Grid container spacing={2} sx={{ alignItems: 'center' }}>
      <Grid size={{ xs: 12, sm: 4 }}>
        <FormControl fullWidth>
          <InputLabel>状态</InputLabel>
          <Select value={status} label="状态" onChange={(e) => setStatus(e.target.value)}>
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
        总项目数: <strong>{data.total}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        总员工数: <strong>{data.items.reduce((sum, p) => sum + p.employee_count, 0)}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        总合同额: <strong>¥{data.items.reduce((sum, p) => sum + (p.contract_amount || 0), 0).toLocaleString()}</strong>
      </Typography>
    </Box>
  ) : null

  return (
    <ReportLayout
      title="项目汇总报表"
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
