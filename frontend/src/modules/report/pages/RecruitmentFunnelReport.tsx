import { useState, useEffect } from 'react'
import {
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  Grid,
  Typography,
  Box,
  Chip,
} from '@mui/material'
import { ReportLayout } from '../components/ReportLayout'
import { ReportTable, renderStatus } from '../components/ReportTable'
import { useExport } from '../components/useReport'

const REPORT_API = '/api'

interface RecruitmentFunnel {
  job_id: number
  job_title: string
  department_name: string | null
  status: string
  headcount: number
  filled_count: number
  candidates_new: number
  candidates_screening: number
  candidates_interview: number
  candidates_offered: number
  candidates_hired: number
  candidates_rejected: number
  conversion_rate: number
}

interface ReportResponse {
  items: RecruitmentFunnel[]
  total: number
  page: number
  page_size: number
  total_pages: number
}

const statusOptions = [
  { value: '', label: '全部' },
  { value: 'draft', label: '草稿' },
  { value: 'open', label: '开放' },
  { value: 'closed', label: '已关闭' },
  { value: 'on_hold', label: '暂停' },
  { value: 'filled', label: '已满' },
]

export function RecruitmentFunnelReport() {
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
      const url = new URL(`${REPORT_API}/reports/recruitment-funnel`, window.location.origin)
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
    exportReport('recruitment_funnel', format, filters, true)
  }

  const columns = [
    { key: 'job_title', label: '职位名称', width: 150 },
    { key: 'department_name', label: '部门', width: 100 },
    {
      key: 'status',
      label: '状态',
      width: 80,
      align: 'center' as const,
      render: (value: string) => renderStatus(value),
    },
    {
      key: 'headcount',
      label: '招聘人数',
      width: 80,
      align: 'center' as const,
    },
    {
      key: 'filled_count',
      label: '已入职',
      width: 70,
      align: 'center' as const,
    },
    {
      key: 'candidates_new',
      label: '新候选人',
      width: 80,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_screening',
      label: '筛选中',
      width: 70,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_interview',
      label: '面试中',
      width: 70,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_offered',
      label: '已发Offer',
      width: 80,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_hired',
      label: '已入职',
      width: 70,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'candidates_rejected',
      label: '已拒绝',
      width: 70,
      align: 'center' as const,
      render: (value: number) => value || 0,
    },
    {
      key: 'conversion_rate',
      label: '转化率',
      width: 80,
      align: 'center' as const,
      render: (value: number) => (
        <Chip
          label={`${value.toFixed(1)}%`}
          size="small"
          color={value > 30 ? 'success' : value > 10 ? 'warning' : 'default'}
        />
      ),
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
        总职位数: <strong>{data.total}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        总招聘人数: <strong>{data.items.reduce((sum, j) => sum + j.headcount, 0)}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        已入职: <strong>{data.items.reduce((sum, j) => sum + j.filled_count, 0)}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        平均转化率:{' '}
        <strong>
          {(
            data.items.reduce((sum, j) => sum + j.conversion_rate, 0) / Math.max(data.items.length, 1)
          ).toFixed(1)}
          %
        </strong>
      </Typography>
    </Box>
  ) : null

  return (
    <ReportLayout
      title="招聘漏斗报表"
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
