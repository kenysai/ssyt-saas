import { Tag } from 'antd'
import { FilterSelect } from '@/components/antd/FilterControls'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, MonthRangePicker, type MonthRange, DEFAULT_PAGE_SIZE } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'
import { listJoin } from '@/utils/list'

interface ProjectRef {
  project_id: number
  project_name: string
  allocation: number
}

interface AbnormalMonth {
  month: string
  total_allocation: number
}

interface BenchOverloadItem {
  employee_id: number
  employee_name: string
  employee_no: string
  base_level: string | null
  department_name: string | null
  total_allocation: number
  category: 'idle' | 'under' | 'over'
  project_count: number
  projects: ProjectRef[]
  month: string
  period_start?: string
  period_end?: string
  months?: number
  abnormal_months?: AbnormalMonth[]
}

const CATEGORY_COLOR: Record<string, 'error' | 'warning' | 'default'> = {
  idle: 'error',
  under: 'warning',
  over: 'error',
}

function defaultMonthRange(): MonthRange {
  const now = new Date()
  const cur = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  return { start: cur, end: cur }
}

export function BenchOverloadReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [range, setRange] = useState<MonthRange>(defaultMonthRange)
  const [category, setCategory] = useState<string>('')
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const isRange = range.start !== range.end
  const queryParams = useMemo(() => {
    const p: Record<string, string | number> = isRange
      ? { start_month: range.start, end_month: range.end }
      : { month: range.start }
    if (category) p.category = category
    return p
  }, [isRange, range.start, range.end, category])

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'bench-overload', range.start, range.end, category],
    queryFn: () => reportApi.getAllPages<BenchOverloadItem>('/bench-overload', queryParams),
    enabled: !!range.start && !!range.end,
  })

  const columns: ColumnDef<BenchOverloadItem>[] = useMemo(() => [
    { field: 'employee_no', headerName: t('report.benchOverload.col.employeeNo'), width: 110 },
    { field: 'employee_name', headerName: t('report.benchOverload.col.employeeName'), width: 120 },
    {
      field: 'base_level',
      headerName: t('report.benchOverload.col.baseLevel'),
      width: 100,
      valueGetter: (value: string | null) => (value ? t(`level.${value}`, String(value)) : '-'),
    },
    {
      field: 'department_name',
      headerName: t('report.benchOverload.col.department'),
      width: 150,
      valueGetter: (value: string | null) => value || '-',
    },
    {
      field: 'category',
      headerName: t('report.benchOverload.col.category'),
      width: 140,
      renderCell: (params) => (
        <Tag color={CATEGORY_COLOR[String(params.value)] || 'default'}>
          {t(`report.benchOverload.category.${params.value}`)}
        </Tag>
      ),
    },
    {
      field: 'total_allocation',
      headerName: t('report.benchOverload.col.allocation'),
      width: 110,
      renderCell: (params) => (
        <Tag
          color={params.row.category === 'under' ? 'warning' : 'error'}
          variant="outlined"
        >
          {`${params.value}%`}
        </Tag>
      ),
    },
    { field: 'project_count', headerName: t('report.benchOverload.col.projectCount'), width: 100 },
    {
      field: 'projects',
      headerName: t('report.benchOverload.col.projects'),
      flex: 1,
      minWidth: 200,
      valueGetter: (value: ProjectRef[] | undefined) =>
        value && value.length > 0
          ? listJoin(value.map((p) => `${p.project_name} (${p.allocation}%)`))
          : '-',
    },
    ...(isRange
      ? [
          {
            field: 'abnormal_months',
            headerName: t('report.benchOverload.col.abnormalMonths'),
            width: 220,
            valueGetter: (value: AbnormalMonth[] | undefined) =>
              value && value.length > 0
                ? listJoin(value.map((m) => `${m.month} (${m.total_allocation}%)`))
                : '-',
          } satisfies ColumnDef<BenchOverloadItem>,
        ]
      : []),
  ], [t, isRange])

  const idleCount = items.filter((d) => d.category === 'idle').length
  const underCount = items.filter((d) => d.category === 'under').length
  const overCount = items.filter((d) => d.category === 'over').length

  return (
    <ReportLayout
      filters={
        <>
          <MonthRangePicker
            label={t('report.benchOverload.filter.range')}
            value={range}
            onChange={setRange}
          />
          {/* The filter row keeps one control height, as the month range beside it does: the name is on the control. */}
          <FilterSelect
            label={t('report.benchOverload.filter.category')}
            value={category}
            onChange={setCategory}
            options={[
              { value: '', label: t('report.benchOverload.category.all') },
              { value: 'idle', label: t('report.benchOverload.category.idle') },
              { value: 'under', label: t('report.benchOverload.category.under') },
              { value: 'over', label: t('report.benchOverload.category.over') },
            ]}
            style={{ width: 130 }}
          />
        </>
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'bench-overload'] })}
      onExport={() => exportReport('bench_overload', format, queryParams, true)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.benchOverload.fetchFailed') : null}
      summary={
        <PageStats
          items={[
            { label: t('report.benchOverload.stat.totalAbnormal'), value: items.length },
            { label: t('report.benchOverload.stat.idleCount'), value: idleCount, color: 'error' },
            { label: t('report.benchOverload.stat.underCount'), value: underCount, color: 'warning' },
            { label: t('report.benchOverload.stat.overCount'), value: overCount, color: 'error' },
          ]}
        />
      }
    >
      <DataTable
        columns={columns}
        rows={items}
        loading={isFetching}
        getRowId={(row) => row.employee_id}
        initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
      />
    </ReportLayout>
  )
}
