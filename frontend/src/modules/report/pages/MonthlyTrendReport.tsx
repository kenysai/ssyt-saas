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

const metricOptions = [
  { value: 'active_employees', label: '活跃员工' },
  { value: 'active_projects', label: '活跃项目' },
  { value: 'new_candidates', label: '新候选人' },
  { value: 'hired_count', label: '入职人数' },
  { value: 'allocation_issues', label: '分配问题' },
]

export function MonthlyTrendReport() {
  const now = new Date()
  const sixMonthsAgo = new Date(now.getFullYear(), now.getMonth() - 5, 1)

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
  }, [metric, startMonth, endMonth])

  const handleExport = () => {
    exportReport('monthly_trend', format, { metric, start_month: startMonth, end_month: endMonth }, false)
  }

  const columns = [
    {
      key: 'month',
      label: '月份',
      width: 120,
      render: (value: string) => {
        const [year, month] = value.split('-')
        return `${year}年${parseInt(month)}月`
      },
    },
    {
      key: 'value',
      label: '数值',
      width: 100,
      align: 'center' as const,
      render: (value: number) => value.toLocaleString(),
    },
    {
      key: 'label',
      label: '备注',
      render: (value?: string) => value || '-',
    },
  ]

  const filters = (
    <Grid container spacing={2} sx={{ alignItems: 'center' }}>
      <Grid size={{ xs: 12, sm: 3 }}>
        <FormControl fullWidth>
          <InputLabel>指标</InputLabel>
          <Select value={metric} label="指标" onChange={(e) => setMetric(e.target.value)}>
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
          label="开始月份"
          type="month"
          value={startMonth}
          onChange={(e) => setStartMonth(e.target.value)}
          fullWidth
          slotProps={{ inputLabel: { shrink: true } }}
        />
      </Grid>
      <Grid size={{ xs: 12, sm: 3 }}>
        <TextField
          label="结束月份"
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
        总计: <strong>{data.total.toLocaleString()}</strong>
      </Typography>
      <Typography variant="body2" color="text.secondary">
        平均: <strong>{data.average.toFixed(1)}</strong>
      </Typography>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
        <Typography variant="body2" color="text.secondary">
          趋势:
        </Typography>
        <Chip
          label={data.trend === 'up' ? '上升' : data.trend === 'down' ? '下降' : '稳定'}
          size="small"
          color={data.trend === 'up' ? 'success' : data.trend === 'down' ? 'error' : 'default'}
        />
      </Box>
    </Box>
  ) : null

  return (
    <ReportLayout
      title="月度趋势报表"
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
