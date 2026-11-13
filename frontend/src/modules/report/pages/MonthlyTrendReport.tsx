import { Tag } from 'antd'
import { FilterSelect } from '@/components/antd/FilterControls'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, MonthRangePicker, type MonthRange, DEFAULT_PAGE_SIZE } from '@/components'
import { Box, Text } from '@/ui'
import { CategoryBarChart } from '../components/charts/CategoryBarChart'
import { TrendLineChart } from '../components/charts/TrendLineChart'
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

// The metrics the endpoint answers, and the shape each one is drawn in.
// A level that only moves as people join or leave reads as a line; a count of what happened in a month reads as
// columns, where a month in which nothing happened is a gap at zero rather than a slope drawn between two readings.
const METRICS: { value: string; kind: 'line' | 'column' }[] = [
  { value: 'active_employees', kind: 'line' },
  { value: 'active_projects', kind: 'line' },
  { value: 'new_candidates', kind: 'column' },
  { value: 'hired_count', kind: 'column' },
  { value: 'allocation_issues', kind: 'line' },
]

const CHART_HEIGHT = 260
// The panel the dashboard draws its charts in, so a chart looks the same on either page.
const CARD = { border: '1px solid', borderColor: 'divider', borderRadius: '12px', p: 2 } as const

const toMonthString = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`

export function MonthlyTrendReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()

  const metricOptions = METRICS.map((m) => ({ value: m.value, label: t(`report.trend.metric.${m.value}`) }))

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
  const kind = METRICS.find((m) => m.value === metric)?.kind ?? 'line'
  const metricLabel = metricOptions.find((option) => option.value === metric)?.label ?? metric
  // A series that never moves is not a trend: the figures above and the table below already say it, and a flat line
  // across 260 pixels says no more than they do.
  const flat = rows.length > 0 && rows.every((row) => row.value === rows[0].value)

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
          {/* The filter row keeps one control height, as the month range beside it does: the name is on the control. */}
          <FilterSelect label={t('report.trend.filter.metric')} value={metric} onChange={setMetric} options={metricOptions} style={{ width: 130 }} />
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
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            <PageStats
              items={[
                { label: t('report.trend.stat.total'), value: data.total.toLocaleString() },
                { label: t('report.trend.stat.average'), value: data.average.toFixed(1) },
                {
                  label: t('report.trend.stat.trend'),
                  value: (
                    <Tag color={data.trend === 'up' ? 'success' : data.trend === 'down' ? 'error' : 'default'}>
                      {data.trend === 'up'
                        ? t('report.trend.trendValue.up')
                        : data.trend === 'down'
                        ? t('report.trend.trendValue.down')
                        : t('report.trend.trendValue.stable')}
                    </Tag>
                  ),
                },
              ]}
            />
            {/* The same readings the table lists below, drawn: a month range with nothing in it has no chart to draw,
                and the table under it already says so. */}
            {rows.length > 0 && !flat && (
              <Box sx={CARD}>
                <Text variant="subtitle2" sx={{ fontWeight: 600, mb: 1.5 }}>
                  {t('report.trend.chart.title', { metric: metricLabel })}
                </Text>
                {kind === 'column' ? (
                  <CategoryBarChart
                    data={rows.map((row) => ({ name: row.month, value: row.value }))}
                    height={CHART_HEIGHT}
                    valueLabel={(value) => value.toLocaleString()}
                  />
                ) : (
                  <TrendLineChart data={rows.map((row) => ({ month: row.month, value: row.value }))} height={CHART_HEIGHT} />
                )}
              </Box>
            )}
          </Box>
        )
      }
    >
      <DataTable rows={rows} columns={columns} getRowId={(row) => row.month} loading={isFetching} initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }} />
    </ReportLayout>
  )
}
