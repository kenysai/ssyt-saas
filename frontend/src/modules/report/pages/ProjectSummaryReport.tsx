import type { ColumnDef } from '@/components/table/types'
import { FilterSelect } from '@/components/antd/FilterControls'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, DEFAULT_PAGE_SIZE, ClientName, clientLabel } from '@/components'
import { clientApi } from '@/modules/project/api'
import { employeeApi } from '@/modules/employee/api'
import { ReportLayout } from '../components/ReportLayout'
import { renderStatus } from '../components/reportRenderers'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

interface ProjectSummary {
  project_id: number
  project_name: string
  project_code: string | null
  client_name: string
  client_short_name: string | null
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
  const [clientId, setClientId] = useState<number | ''>('')
  const [ownerId, setOwnerId] = useState<number | ''>('')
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

  // The clients and the people the projects may be narrowed to, as on the project list: the names the picker shows
  // are the names the report shows.
  const { data: clientsData } = useQuery({ queryKey: ['clients', 'options'], queryFn: () => clientApi.list({ page_size: 1000 }) })
  const { data: employeesData } = useQuery({
    queryKey: ['employees', 'options', 'active'],
    queryFn: () => employeeApi.options({ status: 'active', limit: 1000 }),
  })
  const clientOptions = useMemo(() => [
    { value: '', label: t('report.project.filter.allClients') },
    ...(clientsData?.success ? clientsData.data.items : []).map((c) => ({ value: c.id, label: clientLabel(c.short_name, c.name) })),
  ], [clientsData, t])
  const ownerOptions = useMemo(() => [
    { value: '', label: t('report.project.filter.allOwners') },
    ...(employeesData?.success ? employeesData.data : []).map((e) => ({ value: e.id, label: e.name })),
  ], [employeesData, t])

  const filters = {
    ...(status ? { status } : {}),
    ...(clientId ? { client_id: clientId } : {}),
    ...(ownerId ? { owner_id: ownerId } : {}),
  }

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'project-summary', status, clientId, ownerId],
    queryFn: () => reportApi.getAllPages<ProjectSummary>('/project-summary', filters),
  })

  const columns: ColumnDef<ProjectSummary>[] = useMemo(() => [
    { field: 'project_code', headerName: t('report.project.col.projectCode'), width: 120, valueGetter: orDash },
    { field: 'project_name', headerName: t('report.project.col.projectName'), flex: 1.2, minWidth: 160 },
    { field: 'client_name', headerName: t('report.project.col.client'), width: 140, valueGetter: (_, row) => clientLabel(row.client_short_name, row.client_name), renderCell: ({ row }) => <ClientName shortName={row.client_short_name} name={row.client_name} /> },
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

  const exportFilters: Record<string, unknown> = filters

  return (
    <ReportLayout
      filters={
        // The filter row keeps one control height; the name is on the control, as on the month range.
        <>
          <FilterSelect label={t('report.project.filter.client')} value={clientId} onChange={setClientId} options={clientOptions} showSearch optionFilterProp="label" style={{ width: 180 }} />
          <FilterSelect label={t('report.project.filter.owner')} value={ownerId} onChange={setOwnerId} options={ownerOptions} showSearch optionFilterProp="label" style={{ width: 160 }} />
          <FilterSelect label={t('report.project.col.status')} value={status} onChange={setStatus} options={statusOptions} style={{ width: 120 }} />
        </>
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
