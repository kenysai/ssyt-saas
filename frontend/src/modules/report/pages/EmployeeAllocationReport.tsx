import { Box, Chip, Tooltip } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, MonthRangePicker, type MonthRange, DEFAULT_PAGE_SIZE } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

interface EmployeeAllocation {
  employee_id: number
  employee_name: string
  employee_no: string
  department_name: string | null
  total_allocation: number
  project_count: number
  projects: Array<{ project_id: number; project_name: string; allocation: number }>
  is_valid: boolean
  month: string
  months?: number
  abnormal_months?: Array<{ month: string; total_allocation: number }>
}

const MAX_PROJECT_CHIPS = 3

export function EmployeeAllocationReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [range, setRange] = useState<MonthRange>(() => {
    const now = new Date()
    const cur = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
    return { start: cur, end: cur }
  })
  const isPeriod = range.start !== range.end
  const monthParams = isPeriod ? { start_month: range.start, end_month: range.end } : { month: range.start }
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'employee-allocation', range.start, range.end],
    queryFn: () => reportApi.getAllPages<EmployeeAllocation>('/employee-allocation', monthParams),
    enabled: !!range.start && !!range.end,
  })

  const columns: ColumnDef<EmployeeAllocation>[] = useMemo(() => [
    { field: 'employee_no', headerName: t('report.empAlloc.col.employeeNo'), width: 120 },
    { field: 'employee_name', headerName: t('report.empAlloc.col.employeeName'), width: 140 },
    {
      field: 'department_name',
      headerName: t('report.empAlloc.col.department'),
      width: 160,
      valueGetter: (value: string | null) => value || '-',
    },
    {
      field: 'total_allocation',
      headerName: t('report.empAlloc.col.allocation'),
      width: 110,
      align: 'center',
      headerAlign: 'center',
      renderCell: (params) => (
        <Tooltip title={params.row.is_valid ? t('report.empAlloc.tooltip.normal') : t('report.empAlloc.tooltip.abnormal')}>
          <Chip
            label={`${params.value}%`}
            size="small"
            color={params.value === 100 ? 'success' : params.value > 100 ? 'warning' : 'error'}
          />
        </Tooltip>
      ),
    },
    ...(isPeriod ? [{
      field: 'abnormal_months',
      headerName: t('report.empAlloc.col.abnormalMonths'),
      minWidth: 200,
      sortable: false,
      valueGetter: (value: EmployeeAllocation['abnormal_months']) =>
        (value ?? []).map((m) => `${m.month}: ${m.total_allocation}%`).join('; '),
    } satisfies ColumnDef<EmployeeAllocation>] : []),
    { field: 'project_count', headerName: t('report.empAlloc.col.projectCount'), width: 100, align: 'center', headerAlign: 'center' },
    {
      field: 'projects',
      headerName: t('report.empAlloc.col.projectDetail'),
      flex: 1,
      minWidth: 280,
      sortable: false,
      renderCell: (params) => {
        const projects: EmployeeAllocation['projects'] = params.value ?? []
        const full = projects.map((p) => `${p.project_name}(${p.allocation}%)`).join('、')
        return (
          <Tooltip title={full}>
            <Box sx={{ display: 'flex', gap: 0.5, overflow: 'hidden' }}>
              {projects.slice(0, MAX_PROJECT_CHIPS).map((p) => (
                <Chip key={p.project_id} label={`${p.project_name}(${p.allocation}%)`} size="small" variant="outlined" />
              ))}
              {projects.length > MAX_PROJECT_CHIPS && <Chip label={`+${projects.length - MAX_PROJECT_CHIPS}`} size="small" />}
            </Box>
          </Tooltip>
        )
      },
    },
  ], [t, isPeriod])

  const validCount = items.filter((i) => i.is_valid).length

  return (
    <ReportLayout
      filters={
        <MonthRangePicker label={t('report.empAlloc.filter.range')} value={range} onChange={setRange} />
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'employee-allocation'] })}
      onExport={() => exportReport('employee_allocation', format, monthParams, true)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.empAlloc.fetchFailed') : null}
      summary={
        <PageStats
          items={[
            { label: t('report.empAlloc.stat.totalCount'), value: items.length },
            { label: t('report.empAlloc.stat.normalCount'), value: validCount, color: 'green' },
            { label: t('report.empAlloc.stat.abnormalCount'), value: items.length - validCount, color: 'red' },
          ]}
        />
      }
    >
      <DataTable rows={items} columns={columns} getRowId={(row) => row.employee_id} loading={isFetching} initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }} />
    </ReportLayout>
  )
}
