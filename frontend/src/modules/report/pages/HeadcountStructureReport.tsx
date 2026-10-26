import { Box, Button, Chip, IconButton, Typography } from '@mui/material'
import { ChevronRight, ExpandMore } from '@mui/icons-material'
import type { GridColDef } from '@mui/x-data-grid'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, PageStats, MonthRangePicker, type MonthRange } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

interface HeadcountStructureItem {
  department_id: number
  department_name: string
  parent_id: number | null
  level: number
  active_headcount: number
  new_hires: number
  resignations: number
  net_change: number
  turnover_rate: number
  intern_count: number
  junior_count: number
  mid_count: number
  senior_count: number
  staff_count: number
  expert_count: number
  period_start: string
  period_end: string
}

function defaultMonthRange(): MonthRange {
  const now = new Date()
  const cur = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  return { start: cur, end: cur }
}

export function HeadcountStructureReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [range, setRange] = useState<MonthRange>(defaultMonthRange)
  const [collapsed, setCollapsed] = useState<Set<number>>(new Set())
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const isRange = range.start !== range.end
  const queryParams = useMemo(() => (
    isRange ? { start_month: range.start, end_month: range.end } : { month: range.start }
  ), [isRange, range.start, range.end])

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: ['reports', 'headcount-structure', range.start, range.end],
    queryFn: () => reportApi.getAllPages<HeadcountStructureItem>('/headcount-structure', queryParams),
    enabled: !!range.start && !!range.end,
  })

  const { parentIds, parentMap } = useMemo(() => {
    const ids = new Set<number>()
    const map = new Map<number, number | null>()
    for (const d of items) {
      map.set(d.department_id, d.parent_id)
      if (d.parent_id != null) ids.add(d.parent_id)
    }
    return { parentIds: ids, parentMap: map }
  }, [items])

  const visibleRows = useMemo(() => {
    return items.filter((d) => {
      let cur = d.parent_id
      const seen = new Set<number>()
      while (cur != null && !seen.has(cur)) {
        if (collapsed.has(cur)) return false
        seen.add(cur)
        cur = parentMap.get(cur) ?? null
      }
      return true
    })
  }, [items, collapsed, parentMap])

  const toggle = (id: number) => {
    setCollapsed((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  const allCollapsed = parentIds.size > 0 && collapsed.size >= parentIds.size

  const columns: GridColDef<HeadcountStructureItem>[] = useMemo(() => [
    {
      field: 'department_name',
      headerName: t('report.headcount.col.deptName'),
      flex: 1,
      minWidth: 200,
      sortable: false,
      renderCell: (params) => {
        const row = params.row
        const hasChildren = parentIds.has(row.department_id)
        const isCollapsed = collapsed.has(row.department_id)
        const isRoot = (row.level || 0) === 0
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', pl: (row.level || 0) * 2.5 }}>
            {hasChildren ? (
              <IconButton
                size="small"
                onClick={(e) => {
                  e.stopPropagation()
                  toggle(row.department_id)
                }}
                sx={{ p: 0.25, mr: 0.5 }}
              >
                {isCollapsed ? <ChevronRight fontSize="small" /> : <ExpandMore fontSize="small" />}
              </IconButton>
            ) : (
              <Box sx={{ width: 24, mr: 0.5 }} />
            )}
            <Typography variant="body2" sx={{ fontWeight: isRoot ? 600 : 400 }}>
              {row.department_name}
            </Typography>
          </Box>
        )
      },
    },
    { field: 'active_headcount', headerName: t('report.headcount.col.activeHeadcount'), width: 95, sortable: false },
    { field: 'new_hires', headerName: t('report.headcount.col.newHires'), width: 90, sortable: false },
    { field: 'resignations', headerName: t('report.headcount.col.resignations'), width: 90, sortable: false },
    {
      field: 'net_change',
      headerName: t('report.headcount.col.netChange'),
      width: 85,
      sortable: false,
      renderCell: (params) => {
        const v = Number(params.value || 0)
        return (
          <Typography
            variant="body2"
            color={v > 0 ? 'success.main' : v < 0 ? 'error.main' : 'text.secondary'}
            sx={{ fontWeight: v !== 0 ? 600 : 400 }}
          >
            {v > 0 ? `+${v}` : v}
          </Typography>
        )
      },
    },
    {
      field: 'turnover_rate',
      headerName: t('report.headcount.col.turnoverRate'),
      width: 95,
      sortable: false,
      renderCell: (params) => {
        const v = Number(params.value || 0)
        return (
          <Chip
            label={`${v.toFixed(1)}%`}
            size="small"
            color={v >= 15 ? 'error' : v > 0 ? 'warning' : 'default'}
            variant="outlined"
          />
        )
      },
    },
    { field: 'intern_count', headerName: t('report.headcount.col.intern'), width: 70, sortable: false },
    { field: 'junior_count', headerName: t('report.headcount.col.junior'), width: 70, sortable: false },
    { field: 'mid_count', headerName: t('report.headcount.col.mid'), width: 70, sortable: false },
    { field: 'senior_count', headerName: t('report.headcount.col.senior'), width: 70, sortable: false },
    { field: 'staff_count', headerName: t('report.headcount.col.staff'), width: 70, sortable: false },
    { field: 'expert_count', headerName: t('report.headcount.col.expert'), width: 70, sortable: false },
  ], [t, parentIds, collapsed])

  const totalActive = items.reduce((sum, d) => sum + d.active_headcount, 0)
  const totalNewHires = items.reduce((sum, d) => sum + d.new_hires, 0)
  const totalResignations = items.reduce((sum, d) => sum + d.resignations, 0)
  const totalSeniorPlus = items.reduce(
    (sum, d) => sum + d.senior_count + d.staff_count + d.expert_count,
    0,
  )
  const seniorRatio = totalActive > 0 ? ((totalSeniorPlus / totalActive) * 100).toFixed(1) : '0.0'

  return (
    <ReportLayout
      filters={
        <>
          <MonthRangePicker
            label={t('report.headcount.filter.range')}
            value={range}
            onChange={setRange}
          />
          {parentIds.size > 0 && (
            <Button
              size="small"
              variant="outlined"
              onClick={() => setCollapsed(allCollapsed ? new Set() : new Set(parentIds))}
            >
              {allCollapsed ? t('report.dept.action.expandAll') : t('report.dept.action.collapseAll')}
            </Button>
          )}
        </>
      }
      onRefresh={() => queryClient.invalidateQueries({ queryKey: ['reports', 'headcount-structure'] })}
      onExport={() => exportReport('headcount_structure', format, queryParams, true)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.headcount.fetchFailed') : null}
      summary={
        <PageStats
          items={[
            { label: t('report.headcount.stat.totalActive'), value: totalActive },
            { label: t('report.headcount.stat.totalNewHires'), value: totalNewHires, color: 'green' },
            { label: t('report.headcount.stat.totalResignations'), value: totalResignations, color: 'red' },
            { label: t('report.headcount.stat.seniorRatio'), value: `${seniorRatio}%`, color: 'blue' },
          ]}
        />
      }
    >
      <DataTable
        columns={columns}
        rows={visibleRows}
        loading={isFetching}
        getRowId={(row) => row.department_id}
        initialState={{ pagination: { paginationModel: { pageSize: 50 } } }}
      />
    </ReportLayout>
  )
}
