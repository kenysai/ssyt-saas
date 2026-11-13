import { Tag } from 'antd'
import { FilterSelect } from '@/components/antd/FilterControls'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, DEFAULT_PAGE_SIZE, ClientName, clientLabel } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'
import { listJoin } from '@/utils/list'

interface UncertifiedMember {
  employee_id: number
  employee_name: string
  employee_no: string
}

interface CertificationCoverageItem {
  client_id: number | null
  client_name: string | null
  client_short_name: string | null
  project_id: number
  project_name: string
  project_code: string | null
  status: string
  required_levels: string[]
  active_member_count: number
  certified_count: number
  uncertified_count: number
  coverage_rate: number
  uncertified_members: UncertifiedMember[]
}

const STATUS_COLOR: Record<string, string | undefined> = {
  pending: 'warning',
  active: 'success',
  completed: 'blue',
  cancelled: 'error',
  on_hold: undefined,
}

export function CertificationCoverageReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [status, setStatus] = useState('active')
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const queryParams = useMemo(() => {
    const p: Record<string, string | number> = {}
    if (status) p.status = status
    return p
  }, [status])

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'certification-coverage', status],
    queryFn: () => reportApi.getAllPages<CertificationCoverageItem>('/certification-coverage', queryParams),
  })

  const columns: ColumnDef<CertificationCoverageItem>[] = useMemo(() => [
    {
      field: 'client_name',
      headerName: t('report.certCoverage.col.clientName'),
      width: 150,
      valueGetter: (_, row) => clientLabel(row.client_short_name, row.client_name),
      renderCell: ({ row }) => <ClientName shortName={row.client_short_name} name={row.client_name} />,
    },
    {
      field: 'project_code',
      headerName: t('report.certCoverage.col.projectCode'),
      width: 110,
      valueGetter: (value: string | null) => value || '-',
    },
    { field: 'project_name', headerName: t('report.certCoverage.col.projectName'), width: 170 },
    {
      field: 'status',
      headerName: t('report.certCoverage.col.status'),
      width: 100,
      renderCell: (params) => (
        <Tag color={STATUS_COLOR[String(params.value)] || 'default'}>{t(`report.project.statusOption.${params.value}`)}</Tag>
      ),
    },
    {
      field: 'required_levels',
      headerName: t('report.certCoverage.col.requiredLevels'),
      width: 150,
      valueGetter: (value: string[] | undefined) =>
        value && value.length > 0 ? listJoin(value) : t('report.certCoverage.anyLevel'),
    },
    { field: 'active_member_count', headerName: t('report.certCoverage.col.activeMembers'), width: 95 },
    { field: 'certified_count', headerName: t('report.certCoverage.col.certifiedCount'), width: 90 },
    { field: 'uncertified_count', headerName: t('report.certCoverage.col.uncertifiedCount'), width: 90 },
    {
      field: 'coverage_rate',
      headerName: t('report.certCoverage.col.coverageRate'),
      width: 115,
      renderCell: (params) => {
        if (params.row.active_member_count === 0) return '-'
        const v = Number(params.value || 0)
        return (
          <Tag variant="outlined" color={v >= 80 ? 'success' : v >= 50 ? 'warning' : 'error'}>
            {`${v.toFixed(1)}%`}
          </Tag>
        )
      },
    },
    {
      field: 'uncertified_members',
      headerName: t('report.certCoverage.col.uncertifiedMembers'),
      flex: 1,
      minWidth: 200,
      renderCell: (params) => {
        if (params.row.active_member_count === 0) return '-'
        const list = (params.value as UncertifiedMember[] | undefined) ?? []
        if (list.length === 0) {
          return <Tag variant="outlined" color="success">{t('report.certCoverage.allCertified')}</Tag>
        }
        return listJoin(list.map((m) => `${m.employee_name} (${m.employee_no})`))
      },
    },
  ], [t])

  const totalMembers = items.reduce((sum, d) => sum + d.active_member_count, 0)
  const totalCertified = items.reduce((sum, d) => sum + d.certified_count, 0)
  const overallCoverage = totalMembers > 0 ? ((totalCertified / totalMembers) * 100).toFixed(1) : '100.0'

  return (
    <ReportLayout
      filters={
        <FilterSelect
          label={t('report.certCoverage.filter.status')}
          value={status}
          onChange={(v: string) => setStatus(v)}
          options={[
            { value: '', label: t('report.project.statusOption.all') },
            { value: 'active', label: t('report.project.statusOption.active') },
            { value: 'pending', label: t('report.project.statusOption.pending') },
            { value: 'completed', label: t('report.project.statusOption.completed') },
            { value: 'on_hold', label: t('report.project.statusOption.on_hold') },
          ]}
          style={{ width: 120 }}
        />
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'certification-coverage'] })}
      onExport={() => exportReport('certification_coverage', format, queryParams, true)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.certCoverage.fetchFailed') : null}
      summary={
        <PageStats
          items={[
            { label: t('report.certCoverage.stat.totalProjects'), value: items.length },
            { label: t('report.certCoverage.stat.totalActiveMembers'), value: totalMembers },
            { label: t('report.certCoverage.stat.totalCertified'), value: totalCertified, color: 'success' },
            { label: t('report.certCoverage.stat.overallCoverage'), value: `${overallCoverage}%`, color: 'info' },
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
