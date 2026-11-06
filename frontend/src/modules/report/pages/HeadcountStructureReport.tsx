import { Box, Button, Chip, Typography } from '@mui/material'
import { UnfoldLess as UnfoldLessIcon, UnfoldMore as UnfoldMoreIcon } from '@mui/icons-material'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { MaterialReactTable, useMaterialReactTable, type MRT_ColumnDef } from 'material-react-table'
import { MRT_Localization_EN } from 'material-react-table/locales/en'
import { MRT_Localization_ZH_HANS } from 'material-react-table/locales/zh-Hans'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { PageStats, MonthRangePicker, type MonthRange } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

interface HeadcountStructureItem {
  department_id: number
  department_name: string
  depth: number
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
}

interface HeadcountNode extends HeadcountStructureItem {
  subtree_active_headcount: number
  subRows: HeadcountNode[]
}

// Rows arrive in tree order with depth; nest them into subRows and roll active headcounts up to parents.
function buildTree(items: HeadcountStructureItem[]): HeadcountNode[] {
  const roots: HeadcountNode[] = []
  const stack: HeadcountNode[] = []
  for (const item of items) {
    const node: HeadcountNode = {
      ...item,
      subtree_active_headcount: item.active_headcount,
      subRows: [],
    }
    while (stack.length > 0 && stack[stack.length - 1].depth >= node.depth) stack.pop()
    const parent = stack[stack.length - 1]
    if (parent) parent.subRows.push(node)
    else roots.push(node)
    stack.push(node)
  }
  const rollUp = (node: HeadcountNode): number => {
    node.subtree_active_headcount =
      node.active_headcount + node.subRows.reduce((sum, child) => sum + rollUp(child), 0)
    return node.subtree_active_headcount
  }
  roots.forEach(rollUp)
  return roots
}

const CENTER = { align: 'center' as const }

function defaultMonthRange(): MonthRange {
  const now = new Date()
  const cur = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
  return { start: cur, end: cur }
}

export function HeadcountStructureReport() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const [range, setRange] = useState<MonthRange>(defaultMonthRange)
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

  const tree = useMemo(() => buildTree(items), [items])

  const columns = useMemo<MRT_ColumnDef<HeadcountNode>[]>(() => [
    {
      accessorKey: 'department_name',
      header: t('report.headcount.col.deptName'),
      size: 240,
    },
    {
      accessorKey: 'subtree_active_headcount',
      header: t('report.headcount.col.subtreeActiveHeadcount'),
      size: 120,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'active_headcount',
      header: t('report.headcount.col.activeHeadcount'),
      size: 95,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'new_hires',
      header: t('report.headcount.col.newHires'),
      size: 90,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'resignations',
      header: t('report.headcount.col.resignations'),
      size: 90,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'net_change',
      header: t('report.headcount.col.netChange'),
      size: 85,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
      Cell: ({ cell }) => {
        const v = Number(cell.getValue<number>() || 0)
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
      accessorKey: 'turnover_rate',
      header: t('report.headcount.col.turnoverRate'),
      size: 95,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
      Cell: ({ cell }) => {
        const v = Number(cell.getValue<number>() || 0)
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
    {
      accessorKey: 'intern_count',
      header: t('report.headcount.col.intern'),
      size: 70,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'junior_count',
      header: t('report.headcount.col.junior'),
      size: 70,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'mid_count',
      header: t('report.headcount.col.mid'),
      size: 70,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'senior_count',
      header: t('report.headcount.col.senior'),
      size: 70,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'staff_count',
      header: t('report.headcount.col.staff'),
      size: 70,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'expert_count',
      header: t('report.headcount.col.expert'),
      size: 70,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
  ], [t])

  const table = useMaterialReactTable({
    columns,
    data: tree,
    getRowId: (row) => String(row.department_id),
    getSubRows: (row) => row.subRows,
    enableExpanding: true,
    enableExpandAll: false,
    enableColumnResizing: true,
    layoutMode: 'grid',
    positionExpandColumn: 'first',
    initialState: { expanded: true },
    state: { isLoading: isFetching && items.length === 0, showProgressBars: isFetching },
    enablePagination: false,
    enableBottomToolbar: false,
    enableStickyHeader: true,
    enableGlobalFilter: false,
    enableColumnFilters: false,
    enableColumnActions: false,
    enableDensityToggle: false,
    enableFullScreenToggle: false,
    enableHiding: false,
    localization: i18n.language.startsWith('zh') ? MRT_Localization_ZH_HANS : MRT_Localization_EN,
    renderTopToolbarCustomActions: ({ table: tbl }) => (
      <Box sx={{ display: 'flex', gap: 1 }}>
        <Button size="small" startIcon={<UnfoldMoreIcon />} onClick={() => tbl.toggleAllRowsExpanded(true)}>
          {t('report.dept.action.expandAll')}
        </Button>
        <Button size="small" startIcon={<UnfoldLessIcon />} onClick={() => tbl.toggleAllRowsExpanded(false)}>
          {t('report.dept.action.collapseAll')}
        </Button>
      </Box>
    ),
    muiTablePaperProps: { elevation: 0, variant: 'outlined', sx: { height: '100%', display: 'flex', flexDirection: 'column' } },
    muiTableContainerProps: { sx: { flex: 1, minHeight: 0 } },
  })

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
        <MonthRangePicker
          label={t('report.headcount.filter.range')}
          value={range}
          onChange={setRange}
        />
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
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', minHeight: 0 }}>
        <Typography variant="caption" color="text.secondary" sx={{ px: 1, pb: 1 }}>
          {t('report.headcount.note')}
        </Typography>
        <Box sx={{ flex: 1, minHeight: 0 }}>
          <MaterialReactTable table={table} />
        </Box>
      </Box>
    </ReportLayout>
  )
}
