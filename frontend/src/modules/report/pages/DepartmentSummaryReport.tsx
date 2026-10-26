import { Box, Button } from '@mui/material'
import { UnfoldLess as UnfoldLessIcon, UnfoldMore as UnfoldMoreIcon } from '@mui/icons-material'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { MaterialReactTable, useMaterialReactTable, type MRT_ColumnDef } from 'material-react-table'
import { MRT_Localization_EN } from 'material-react-table/locales/en'
import { MRT_Localization_ZH_HANS } from 'material-react-table/locales/zh-Hans'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { PageStats } from '@/components'
import { ReportLayout } from '../components/ReportLayout'
import { useExport } from '../components/useExport'
import { reportApi } from '../api'

interface DepartmentSummary {
  department_id: number
  department_name: string
  depth: number
  employee_count: number
  active_project_count: number
  total_allocation: number
  avg_allocation: number
}

interface DepartmentNode extends DepartmentSummary {
  subtree_employee_count: number
  subRows: DepartmentNode[]
}

const QUERY_KEY = ['reports', 'department-summary']

// Rows arrive in tree order with a depth; nest them and roll employee counts up to the parents.
// Active project counts are not rolled up: one project can sit in several departments, so a sum would double count.
function buildTree(items: DepartmentSummary[]): DepartmentNode[] {
  const roots: DepartmentNode[] = []
  const stack: DepartmentNode[] = []
  for (const item of items) {
    const node: DepartmentNode = { ...item, subtree_employee_count: item.employee_count, subRows: [] }
    while (stack.length > 0 && stack[stack.length - 1].depth >= node.depth) stack.pop()
    const parent = stack[stack.length - 1]
    if (parent) parent.subRows.push(node)
    else roots.push(node)
    stack.push(node)
  }
  const rollUp = (node: DepartmentNode): number => {
    node.subtree_employee_count = node.employee_count + node.subRows.reduce((sum, child) => sum + rollUp(child), 0)
    return node.subtree_employee_count
  }
  roots.forEach(rollUp)
  return roots
}

const CENTER = { align: 'center' as const }

export function DepartmentSummaryReport() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: QUERY_KEY,
    queryFn: () => reportApi.getAllPages<DepartmentSummary>('/department-summary'),
  })

  const tree = useMemo(() => buildTree(items), [items])

  const columns = useMemo<MRT_ColumnDef<DepartmentNode>[]>(() => [
    { accessorKey: 'department_name', header: t('report.dept.col.deptName'), size: 260 },
    {
      accessorKey: 'subtree_employee_count',
      header: t('report.dept.col.subtreeEmployeeCount'),
      size: 150,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'employee_count',
      header: t('report.dept.col.employeeCount'),
      size: 110,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'active_project_count',
      header: t('report.dept.col.activeProjectCount'),
      size: 130,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'total_allocation',
      header: t('report.dept.col.totalAllocation'),
      size: 120,
      Cell: ({ cell }) => `${cell.getValue<number>()}%`,
      muiTableHeadCellProps: CENTER,
      muiTableBodyCellProps: CENTER,
    },
    {
      accessorKey: 'avg_allocation',
      header: t('report.dept.col.avgAllocation'),
      size: 120,
      Cell: ({ cell }) => `${cell.getValue<number>().toFixed(1)}%`,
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

  return (
    <ReportLayout
      onRefresh={() => queryClient.invalidateQueries({ queryKey: QUERY_KEY })}
      onExport={() => exportReport('department_summary', format, {}, false)}
      exportLoading={exportLoading}
      exportFormat={format}
      onFormatChange={setFormat}
      error={isError ? t('report.dept.fetchFailed') : null}
      summary={
        <PageStats
          items={[
            { label: t('report.dept.stat.totalDepts'), value: items.length },
            { label: t('report.dept.stat.totalEmployees'), value: items.reduce((sum, d) => sum + d.employee_count, 0) },
            { label: t('report.dept.stat.totalProjects'), value: items.reduce((sum, d) => sum + d.active_project_count, 0) },
          ]}
        />
      }
    >
      <Box sx={{ height: '100%' }}>
        <MaterialReactTable table={table} />
      </Box>
    </ReportLayout>
  )
}
