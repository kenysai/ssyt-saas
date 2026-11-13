import { Button, Table } from 'antd'
import type { TableColumnType } from 'antd'
import { NodeCollapseOutlined, NodeExpandOutlined } from '@ant-design/icons'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState, type Key } from 'react'
import { useTranslation } from 'react-i18next'
import { PageStats } from '@/components'
import { Box } from '@/ui'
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

// antd builds the tree from `children` and draws a toggle only on a row that has them,
// so a leaf keeps no `children` field at all (an empty array would still get an icon).
interface DepartmentNode extends DepartmentSummary {
  subtree_employee_count: number
  children?: DepartmentNode[]
}

const QUERY_KEY = ['reports', 'department-summary']

// Rows arrive in tree order with a depth; nest them and roll employee counts up to the parents.
// Active project counts are not rolled up: one project can sit in several departments, so a sum would double count.
function buildTree(items: DepartmentSummary[]): DepartmentNode[] {
  const roots: DepartmentNode[] = []
  const stack: DepartmentNode[] = []
  for (const item of items) {
    const node: DepartmentNode = { ...item, subtree_employee_count: item.employee_count }
    while (stack.length > 0 && stack[stack.length - 1].depth >= node.depth) stack.pop()
    const parent = stack[stack.length - 1]
    if (parent) {
      if (!parent.children) parent.children = []
      parent.children.push(node)
    } else {
      roots.push(node)
    }
    stack.push(node)
  }
  const rollUp = (node: DepartmentNode): number => {
    const children = node.children ?? []
    node.subtree_employee_count = node.employee_count + children.reduce((sum, child) => sum + rollUp(child), 0)
    return node.subtree_employee_count
  }
  roots.forEach(rollUp)
  return roots
}

const rowKey = (row: DepartmentNode) => String(row.department_id)

// The keys of the rows antd gives an expand toggle: the departments that have children.
function expandableKeysOf(nodes: readonly DepartmentNode[], keys: string[] = []): string[] {
  for (const node of nodes) {
    if (node.children?.length) {
      keys.push(rowKey(node))
      expandableKeysOf(node.children, keys)
    }
  }
  return keys
}

export function DepartmentSummaryReport() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [format, setFormat] = useState<'xlsx' | 'csv'>('xlsx')
  const { exportReport, exportLoading } = useExport()

  const { data: items = [], isFetching, isError } = useQuery({
    queryKey: QUERY_KEY,
    queryFn: () => reportApi.getAllPages<DepartmentSummary>('/department-summary'),
  })

  const tree = useMemo(() => buildTree(items), [items])
  const allExpandedKeys = useMemo(() => expandableKeysOf(tree), [tree])
  // `null` means "the whole tree is open", which is how the report arrives; the toolbar
  // collapses or reopens it. The rows land after the first render, so the default cannot be
  // read from the data at mount, and an explicit key list would go stale on every refetch.
  const [expandedKeys, setExpandedKeys] = useState<readonly Key[] | null>(null)

  const columns = useMemo<TableColumnType<DepartmentNode>[]>(() => [
    { dataIndex: 'department_name', title: t('report.dept.col.deptName'), width: 260 },
    {
      dataIndex: 'subtree_employee_count',
      title: t('report.dept.col.subtreeEmployeeCount'),
      width: 150,
      align: 'center',
    },
    {
      dataIndex: 'employee_count',
      title: t('report.dept.col.employeeCount'),
      width: 110,
      align: 'center',
    },
    {
      dataIndex: 'active_project_count',
      title: t('report.dept.col.activeProjectCount'),
      width: 130,
      align: 'center',
    },
    {
      dataIndex: 'total_allocation',
      title: t('report.dept.col.totalAllocation'),
      width: 120,
      align: 'center',
      render: (value: number) => `${value}%`,
    },
    {
      dataIndex: 'avg_allocation',
      title: t('report.dept.col.avgAllocation'),
      width: 120,
      align: 'center',
      render: (value: number) => `${Number(value).toFixed(1)}%`,
    },
  ], [t])

  // Every column keeps its width, so a narrow window scrolls sideways instead of squeezing them.
  const scrollX = columns.reduce((sum, column) => sum + (Number(column.width) || 0), 0)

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
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', minHeight: 0 }}>
        <Box sx={{ display: 'flex', gap: 1, pb: 1, flexShrink: 0 }}>
          <Button
            size="small"
            icon={<NodeExpandOutlined aria-hidden />}
            aria-label={t('report.dept.action.expandAll')}
            onClick={() => setExpandedKeys(null)}
          >
            {t('report.dept.action.expandAll')}
          </Button>
          <Button
            size="small"
            icon={<NodeCollapseOutlined aria-hidden />}
            aria-label={t('report.dept.action.collapseAll')}
            onClick={() => setExpandedKeys([])}
          >
            {t('report.dept.action.collapseAll')}
          </Button>
        </Box>
        <Table<DepartmentNode>
          rowKey={rowKey}
          columns={columns}
          dataSource={tree}
          loading={isFetching}
          // The wrapper scrolls, not the table body, so the header stays put with `sticky`.
          // While the first rows are on their way the spinner speaks for itself, so the
          // "no data" placeholder underneath it is held back.
          locale={isFetching ? { emptyText: null } : undefined}
          pagination={false}
          size="middle"
          tableLayout="fixed"
          scroll={{ x: scrollX }}
          sticky
          expandable={{
            expandedRowKeys: expandedKeys ?? allExpandedKeys,
            onExpandedRowsChange: (keys) => setExpandedKeys(keys),
          }}
        />
      </Box>
    </ReportLayout>
  )
}
