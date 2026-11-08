import { Chip, MenuItem, Select, FormControl, InputLabel } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, MonthRangePicker, type MonthRange, DEFAULT_PAGE_SIZE } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

interface ClientManmonthItem {
  client_id: number | null
  client_name: string | null
  project_id: number
  project_name: string
  project_code: string | null
  billing_type: string | null
  status: string
  employee_count: number
  total_man_months: number
  monthly_man_months: Record<string, number>
  period_start: string
  period_end: string
  months: number
}

const STATUS_COLOR: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'info' | 'success' | 'warning'> = {
  pending: 'warning',
  active: 'success',
  completed: 'info',
  cancelled: 'error',
  on_hold: 'default',
}

function defaultMonthRange(): MonthRange {
  const now = new Date()
  const cur = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  return { start: cur, end: cur }
}

function monthsBetween(start: string, end: string): string[] {
  const [sy, sm] = start.split('-').map(Number)
  const [ey, em] = end.split('-').map(Number)
  if (!sy || !sm || !ey || !em) return [start]
  const out: string[] = []
  let y = sy
  let m = sm
  while (y < ey || (y === ey && m <= em)) {
    out.push(`${y}-${String(m).padStart(2, '0')}`)
    m += 1
    if (m > 12) {
      m = 1
      y += 1
    }
    if (out.length >= 24) break
  }
  return out
}

export function ClientManmonthReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [range, setRange] = useState<MonthRange>(defaultMonthRange)
  const [status, setStatus] = useState('')
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const isRange = range.start !== range.end
  const monthList = useMemo(() => monthsBetween(range.start, range.end), [range.start, range.end])

  const queryParams = useMemo(() => {
    const p: Record<string, string | number> = isRange
      ? { start_month: range.start, end_month: range.end }
      : { month: range.start }
    if (status) p.status = status
    return p
  }, [isRange, range.start, range.end, status])

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'client-manmonth', range.start, range.end, status],
    queryFn: () => reportApi.getAllPages<ClientManmonthItem>('/client-manmonth', queryParams),
    enabled: !!range.start && !!range.end,
  })

  const columns: ColumnDef<ClientManmonthItem>[] = useMemo(() => [
    {
      field: 'client_name',
      headerName: t('report.clientManmonth.col.clientName'),
      width: 150,
      valueGetter: (value: string | null) => value || '-',
    },
    {
      field: 'project_code',
      headerName: t('report.clientManmonth.col.projectCode'),
      width: 110,
      valueGetter: (value: string | null) => value || '-',
    },
    { field: 'project_name', headerName: t('report.clientManmonth.col.projectName'), flex: 1, minWidth: 160 },
    {
      field: 'billing_type',
      headerName: t('report.clientManmonth.col.billingType'),
      width: 100,
      renderCell: (params) =>
        params.value ? <Chip label={String(params.value).toUpperCase()} size="small" variant="outlined" /> : '-',
    },
    {
      field: 'status',
      headerName: t('report.clientManmonth.col.status'),
      width: 100,
      renderCell: (params) => (
        <Chip
          label={t(`report.project.statusOption.${params.value}`)}
          color={STATUS_COLOR[String(params.value)] || 'default'}
          size="small"
        />
      ),
    },
    { field: 'employee_count', headerName: t('report.clientManmonth.col.employeeCount'), width: 95 },
    {
      field: 'total_man_months',
      headerName: t('report.clientManmonth.col.totalManMonths'),
      width: 115,
      valueGetter: (value: number) => Number(value || 0).toFixed(2),
    },
    ...(monthList.length > 1
      ? monthList.map((m) => ({
          field: `month_${m}`,
          headerName: m,
          width: 90,
          valueGetter: (_: unknown, row: ClientManmonthItem) =>
            Number(row.monthly_man_months?.[m] || 0).toFixed(2),
        } satisfies ColumnDef<ClientManmonthItem>))
      : []),
  ], [t, monthList])

  const totalManMonths = items.reduce((sum, d) => sum + (d.total_man_months || 0), 0)
  const tmManMonths = items
    .filter((d) => d.billing_type?.toLowerCase() === 'tm')
    .reduce((sum, d) => sum + (d.total_man_months || 0), 0)
  const fpManMonths = items
    .filter((d) => d.billing_type?.toLowerCase() === 'fp')
    .reduce((sum, d) => sum + (d.total_man_months || 0), 0)

  return (
    <ReportLayout
      filters={
        <>
          <MonthRangePicker
            label={t('report.clientManmonth.filter.range')}
            value={range}
            onChange={setRange}
          />
          <FormControl size="small" sx={{ width: 120 }}>
            <InputLabel>{t('common.column.status')}</InputLabel>
            <Select value={status} label={t('common.column.status')} onChange={(e) => setStatus(e.target.value)}>
              <MenuItem value="">{t('report.project.statusOption.all')}</MenuItem>
              <MenuItem value="pending">{t('report.project.statusOption.pending')}</MenuItem>
              <MenuItem value="active">{t('report.project.statusOption.active')}</MenuItem>
              <MenuItem value="completed">{t('report.project.statusOption.completed')}</MenuItem>
              <MenuItem value="on_hold">{t('report.project.statusOption.on_hold')}</MenuItem>
              <MenuItem value="cancelled">{t('report.project.statusOption.cancelled')}</MenuItem>
            </Select>
          </FormControl>
        </>
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'client-manmonth'] })}
      onExport={() => exportReport('client_manmonth', format, queryParams, true)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.clientManmonth.fetchFailed') : null}
      summary={
        <PageStats
          items={[
            { label: t('report.clientManmonth.stat.totalProjects'), value: items.length },
            { label: t('report.clientManmonth.stat.totalManMonths'), value: totalManMonths.toFixed(2), color: 'blue' },
            { label: t('report.clientManmonth.stat.tmManMonths'), value: tmManMonths.toFixed(2), color: 'green' },
            { label: t('report.clientManmonth.stat.fpManMonths'), value: fpManMonths.toFixed(2), color: 'purple' },
          ]}
        />
      }
    >
      <DataTable
        columns={columns}
        rows={items}
        loading={isFetching}
        getRowId={(row) => row.project_id}
        initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
      />
    </ReportLayout>
  )
}
