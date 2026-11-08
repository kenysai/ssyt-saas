import { Chip, MenuItem, Select, FormControl, InputLabel } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, MonthRangePicker, type MonthRange, DEFAULT_PAGE_SIZE } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

interface ProjectChurnItem {
  client_id: number | null
  client_name: string | null
  project_id: number
  project_name: string
  project_code: string | null
  status: string
  current_members: number
  joined_count: number
  left_count: number
  transferred_in: number
  transferred_out: number
  rebalanced_count: number
  churn_rate: number
  period_start: string
  period_end: string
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

export function ProjectChurnReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [range, setRange] = useState<MonthRange>(defaultMonthRange)
  const [status, setStatus] = useState('')
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const isRange = range.start !== range.end
  const queryParams = useMemo(() => {
    const p: Record<string, string | number> = isRange
      ? { start_month: range.start, end_month: range.end }
      : { month: range.start }
    if (status) p.status = status
    return p
  }, [isRange, range.start, range.end, status])

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'project-churn', range.start, range.end, status],
    queryFn: () => reportApi.getAllPages<ProjectChurnItem>('/project-churn', queryParams),
    enabled: !!range.start && !!range.end,
  })

  const columns: ColumnDef<ProjectChurnItem>[] = useMemo(() => [
    {
      field: 'client_name',
      headerName: t('report.projectChurn.col.clientName'),
      width: 150,
      valueGetter: (value: string | null) => value || '-',
    },
    {
      field: 'project_code',
      headerName: t('report.projectChurn.col.projectCode'),
      width: 110,
      valueGetter: (value: string | null) => value || '-',
    },
    { field: 'project_name', headerName: t('report.projectChurn.col.projectName'), flex: 1, minWidth: 160 },
    {
      field: 'status',
      headerName: t('report.projectChurn.col.status'),
      width: 100,
      renderCell: (params) => (
        <Chip
          label={t(`report.project.statusOption.${params.value}`)}
          color={STATUS_COLOR[String(params.value)] || 'default'}
          size="small"
        />
      ),
    },
    { field: 'current_members', headerName: t('report.projectChurn.col.currentMembers'), width: 95 },
    { field: 'joined_count', headerName: t('report.projectChurn.col.joinedCount'), width: 95 },
    { field: 'left_count', headerName: t('report.projectChurn.col.leftCount'), width: 95 },
    { field: 'transferred_in', headerName: t('report.projectChurn.col.transferredIn'), width: 95 },
    { field: 'transferred_out', headerName: t('report.projectChurn.col.transferredOut'), width: 95 },
    { field: 'rebalanced_count', headerName: t('report.projectChurn.col.rebalancedCount'), width: 95 },
    {
      field: 'churn_rate',
      headerName: t('report.projectChurn.col.churnRate'),
      width: 115,
      renderCell: (params) => {
        const v = Number(params.value || 0)
        return (
          <Chip
            label={`${v.toFixed(1)}%`}
            size="small"
            color={v >= 30 ? 'error' : v >= 15 ? 'warning' : 'default'}
            variant="outlined"
          />
        )
      },
    },
  ], [t])

  const totalJoined = items.reduce((sum, d) => sum + d.joined_count + d.transferred_in, 0)
  const totalLeft = items.reduce((sum, d) => sum + d.left_count + d.transferred_out, 0)
  const highChurnProjects = items.filter((d) => d.churn_rate >= 30).length

  return (
    <ReportLayout
      filters={
        <>
          <MonthRangePicker
            label={t('report.projectChurn.filter.range')}
            value={range}
            onChange={setRange}
          />
          <FormControl size="small" sx={{ width: 120 }}>
            <InputLabel>{t('report.projectChurn.filter.status')}</InputLabel>
            <Select value={status} label={t('report.projectChurn.filter.status')} onChange={(e) => setStatus(e.target.value)}>
              <MenuItem value="">{t('report.project.statusOption.all')}</MenuItem>
              <MenuItem value="active">{t('report.project.statusOption.active')}</MenuItem>
              <MenuItem value="pending">{t('report.project.statusOption.pending')}</MenuItem>
              <MenuItem value="completed">{t('report.project.statusOption.completed')}</MenuItem>
              <MenuItem value="on_hold">{t('report.project.statusOption.on_hold')}</MenuItem>
            </Select>
          </FormControl>
        </>
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'project-churn'] })}
      onExport={() => exportReport('project_churn', format, queryParams, true)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.projectChurn.fetchFailed') : null}
      summary={
        <PageStats
          items={[
            { label: t('report.projectChurn.stat.totalProjects'), value: items.length },
            { label: t('report.projectChurn.stat.totalJoined'), value: totalJoined, color: 'green' },
            { label: t('report.projectChurn.stat.totalLeft'), value: totalLeft, color: 'orange' },
            { label: t('report.projectChurn.stat.highChurnProjects'), value: highChurnProjects, color: 'red' },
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
