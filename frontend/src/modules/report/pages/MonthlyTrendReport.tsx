import { Chip, FormControl, InputLabel, MenuItem, Select } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, MonthRangePicker, type MonthRange, DEFAULT_PAGE_SIZE } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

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

const toMonthString = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`

export function MonthlyTrendReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const metricOptions = [
    { value: 'active_employees', label: t('report.trend.metric.active_employees') },
    { value: 'active_projects', label: t('report.trend.metric.active_projects') },
    { value: 'new_candidates', label: t('report.trend.metric.new_candidates') },
    { value: 'hired_count', label: t('report.trend.metric.hired_count') },
    { value: 'allocation_issues', label: t('report.trend.metric.allocation_issues') },
  ]

  const [metric, setMetric] = useState('active_employees')
  const [range, setRange] = useState<MonthRange>(() => {
    const now = new Date()
    return { start: toMonthString(new Date(now.getFullYear(), now.getMonth() - 5, 1)), end: toMonthString(now) }
  })
  const startMonth = range.start
  const endMonth = range.end
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const { data, isFetching, isError } = useQuery({
    queryKey: ['reports', 'monthly-trend', metric, startMonth, endMonth],
    queryFn: () => reportApi.get<MonthlyTrendData>('/monthly-trend', { metric, start_month: startMonth, end_month: endMonth }),
    enabled: !!metric && !!startMonth && !!endMonth,
  })
  const rows = data?.data ?? []

  const columns: ColumnDef<MonthlyTrendPoint>[] = useMemo(() => [
    {
      field: 'month',
      headerName: t('report.trend.col.month'),
      width: 140,
      valueFormatter: (value: string) => {
        const [year, month] = value.split('-')
        return t('report.trend.monthFormat', { year, month: parseInt(month) })
      },
    },
    {
      field: 'value',
      headerName: t('report.trend.col.value'),
      width: 120,
      align: 'center',
      headerAlign: 'center',
      valueFormatter: (value: number) => value.toLocaleString(),
    },
    {
      field: 'label',
      headerName: t('report.trend.col.notes'),
      flex: 1,
      minWidth: 160,
      valueGetter: (value?: string) => value || '-',
    },
  ], [t])

  return (
    <ReportLayout
      filters={
        <>
          <FormControl size="small" sx={{ width: 130 }}>
            <InputLabel>{t('report.trend.filter.metric')}</InputLabel>
            <Select value={metric} label={t('report.trend.filter.metric')} onChange={(e) => setMetric(e.target.value)}>
              {metricOptions.map((opt) => (
                <MenuItem key={opt.value} value={opt.value}>
                  {opt.label}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <MonthRangePicker label={t('report.trend.filter.range')} value={range} onChange={setRange} />
        </>
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'monthly-trend'] })}
      onExport={() => exportReport('monthly_trend', format, { metric, start_month: startMonth, end_month: endMonth }, false)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.trend.fetchFailed') : null}
      summary={
        data && (
          <PageStats
            items={[
              { label: t('report.trend.stat.total'), value: data.total.toLocaleString() },
              { label: t('report.trend.stat.average'), value: data.average.toFixed(1) },
              {
                label: t('report.trend.stat.trend'),
                value: (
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
                ),
              },
            ]}
          />
        )
      }
    >
      <DataTable rows={rows} columns={columns} getRowId={(row) => row.month} loading={isFetching} initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }} />
    </ReportLayout>
  )
}
