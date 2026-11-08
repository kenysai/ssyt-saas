import { Chip, MenuItem, Select, FormControl, InputLabel } from '@mui/material'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, DEFAULT_PAGE_SIZE } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

interface UncertifiedMember {
  employee_id: number
  employee_name: string
  employee_no: string
}

interface CertificationCoverageItem {
  client_id: number | null
  client_name: string | null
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

const STATUS_COLOR: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'info' | 'success' | 'warning'> = {
  pending: 'warning',
  active: 'success',
  completed: 'info',
  cancelled: 'error',
  on_hold: 'default',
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
      valueGetter: (value: string | null) => value || '-',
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
        <Chip
          label={t(`report.project.statusOption.${params.value}`)}
          color={STATUS_COLOR[String(params.value)] || 'default'}
          size="small"
        />
      ),
    },
    {
      field: 'required_levels',
      headerName: t('report.certCoverage.col.requiredLevels'),
      width: 150,
      valueGetter: (value: string[] | undefined) =>
        value && value.length > 0 ? value.join(', ') : t('report.certCoverage.anyLevel'),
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
          <Chip
            label={`${v.toFixed(1)}%`}
            size="small"
            color={v >= 80 ? 'success' : v >= 50 ? 'warning' : 'error'}
            variant="outlined"
          />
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
          return <Chip label={t('report.certCoverage.allCertified')} size="small" color="success" variant="outlined" />
        }
        return list.map((m) => `${m.employee_name} (${m.employee_no})`).join(', ')
      },
    },
  ], [t])

  const totalMembers = items.reduce((sum, d) => sum + d.active_member_count, 0)
  const totalCertified = items.reduce((sum, d) => sum + d.certified_count, 0)
  const overallCoverage = totalMembers > 0 ? ((totalCertified / totalMembers) * 100).toFixed(1) : '100.0'

  return (
    <ReportLayout
      filters={
        <FormControl size="small" sx={{ width: 120 }}>
          <InputLabel>{t('report.certCoverage.filter.status')}</InputLabel>
          <Select value={status} label={t('report.certCoverage.filter.status')} onChange={(e) => setStatus(e.target.value)}>
            <MenuItem value="">{t('report.project.statusOption.all')}</MenuItem>
            <MenuItem value="active">{t('report.project.statusOption.active')}</MenuItem>
            <MenuItem value="pending">{t('report.project.statusOption.pending')}</MenuItem>
            <MenuItem value="completed">{t('report.project.statusOption.completed')}</MenuItem>
            <MenuItem value="on_hold">{t('report.project.statusOption.on_hold')}</MenuItem>
          </Select>
        </FormControl>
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
            { label: t('report.certCoverage.stat.totalCertified'), value: totalCertified, color: 'green' },
            { label: t('report.certCoverage.stat.overallCoverage'), value: `${overallCoverage}%`, color: 'blue' },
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
