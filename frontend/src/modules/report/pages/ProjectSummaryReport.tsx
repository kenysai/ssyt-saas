import { FormControl, InputLabel, MenuItem, Select } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, DEFAULT_PAGE_SIZE } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { renderStatus } from '../components/reportRenderers'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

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

const orDash = (value: string | null) => value || '-'

export function ProjectSummaryReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [status, setStatus] = useState('')
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const statusOptions = [
    { value: '', label: t('report.project.statusOption.all') },
    { value: 'pending', label: t('report.project.statusOption.pending') },
    { value: 'active', label: t('report.project.statusOption.active') },
    { value: 'completed', label: t('report.project.statusOption.completed') },
    { value: 'cancelled', label: t('report.project.statusOption.cancelled') },
    { value: 'on_hold', label: t('report.project.statusOption.on_hold') },
  ]

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'project-summary', status],
    queryFn: () => reportApi.getAllPages<ProjectSummary>('/project-summary', status ? { status } : undefined),
  })

  const columns: ColumnDef<ProjectSummary>[] = useMemo(() => [
    { field: 'project_code', headerName: t('report.project.col.projectCode'), width: 120, valueGetter: orDash },
    { field: 'project_name', headerName: t('report.project.col.projectName'), flex: 1.2, minWidth: 160 },
    { field: 'client_name', headerName: t('report.project.col.client'), width: 140 },
    {
      field: 'status',
      headerName: t('report.project.col.status'),
      width: 100,
      align: 'center',
      headerAlign: 'center',
      renderCell: (params) => renderStatus(params.value, t),
    },
    { field: 'phase', headerName: t('report.project.col.phase'), width: 100, valueGetter: orDash },
    { field: 'owner_name', headerName: t('report.project.col.owner'), width: 110, valueGetter: orDash },
    { field: 'start_date', headerName: t('report.project.col.startDate'), width: 110, valueGetter: orDash },
    { field: 'end_date', headerName: t('report.project.col.endDate'), width: 110, valueGetter: orDash },
    {
      field: 'contract_amount',
      headerName: t('report.project.col.contractAmount'),
      width: 130,
      align: 'right',
      headerAlign: 'right',
      valueFormatter: (value: number | null) => (value ? `¥${value.toLocaleString()}` : '-'),
    },
    { field: 'employee_count', headerName: t('report.project.col.employeeCount'), width: 100, align: 'center', headerAlign: 'center' },
    {
      field: 'total_allocation',
      headerName: t('report.project.col.totalAllocation'),
      width: 100,
      align: 'center',
      headerAlign: 'center',
      valueFormatter: (value: number) => `${value}%`,
    },
  ], [t])

  const exportFilters: Record<string, unknown> = status ? { status } : {}

  return (
    <ReportLayout
      filters={
        <FormControl size="small" sx={{ width: 120 }}>
          <InputLabel>{t('report.project.col.status')}</InputLabel>
          <Select value={status} label={t('report.project.col.status')} onChange={(e) => setStatus(e.target.value)}>
            {statusOptions.map((opt) => (
              <MenuItem key={opt.value} value={opt.value}>
                {opt.label}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'project-summary'] })}
      onExport={() => exportReport('project_summary', format, exportFilters, true)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.project.fetchFailed') : null}
      summary={
        <PageStats
          items={[
            { label: t('report.project.stat.totalProjects'), value: items.length },
            { label: t('report.project.stat.totalEmployees'), value: items.reduce((sum, p) => sum + p.employee_count, 0) },
            {
              label: t('report.project.stat.totalContract'),
              value: `¥${items.reduce((sum, p) => sum + (p.contract_amount || 0), 0).toLocaleString()}`,
            },
          ]}
        />
      }
    >
      <DataTable rows={items} columns={columns} getRowId={(row) => row.project_id} loading={isFetching} initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }} />
    </ReportLayout>
  )
}
