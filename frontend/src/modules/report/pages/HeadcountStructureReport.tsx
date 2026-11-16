import { Button, Table, Tag } from 'antd'
import type { TableColumnType } from 'antd'
import { NodeCollapseOutlined, NodeExpandOutlined } from '@ant-design/icons'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState, type Key } from 'react'
import { useTranslation } from 'react-i18next'
import { PageStats, MonthRangePicker, type MonthRange } from '@/components'
import { Box, Text } from '@/ui'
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

// antd builds the tree from `children` and draws a toggle only on a row that has them,
// so a leaf keeps no `children` field at all (an empty array would still get an icon).
interface HeadcountNode extends HeadcountStructureItem {
  subtree_active_headcount: number
  children?: HeadcountNode[]
}

// Rows arrive in tree order with depth; nest them into children and roll active headcounts up to parents.
function buildTree(items: HeadcountStructureItem[]): HeadcountNode[] {
  const roots: HeadcountNode[] = []
  const stack: HeadcountNode[] = []
  for (const item of items) {
    const node: HeadcountNode = {
      ...item,
      subtree_active_headcount: item.active_headcount,
    }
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
  const rollUp = (node: HeadcountNode): number => {
    const children = node.children ?? []
    node.subtree_active_headcount =
      node.active_headcount + children.reduce((sum, child) => sum + rollUp(child), 0)
    return node.subtree_active_headcount
  }
  roots.forEach(rollUp)
  return roots
}

const rowKey = (row: HeadcountNode) => String(row.department_id)

// The keys of the rows antd gives an expand toggle: the departments that have children.
function expandableKeysOf(nodes: readonly HeadcountNode[], keys: string[] = []): string[] {
  for (const node of nodes) {
    if (node.children?.length) {
      keys.push(rowKey(node))
      expandableKeysOf(node.children, keys)
    }
  }
  return keys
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
  const allExpandedKeys = useMemo(() => expandableKeysOf(tree), [tree])
  // `null` means "the whole tree is open", which is how the report arrives; the toolbar
  // collapses or reopens it. The rows land after the first render, so the default cannot be
  // read from the data at mount, and an explicit key list would go stale on every refetch.
  const [expandedKeys, setExpandedKeys] = useState<readonly Key[] | null>(null)

  const columns = useMemo<TableColumnType<HeadcountNode>[]>(() => [
    {
      dataIndex: 'department_name',
      title: t('report.headcount.col.deptName'),
      width: 240,
    },
    {
      dataIndex: 'subtree_active_headcount',
      title: t('report.headcount.col.subtreeActiveHeadcount'),
      width: 120,
      align: 'center',
    },
    {
      dataIndex: 'active_headcount',
      title: t('report.headcount.col.activeHeadcount'),
      width: 95,
      align: 'center',
    },
    {
      dataIndex: 'new_hires',
      title: t('report.headcount.col.newHires'),
      width: 90,
      align: 'center',
    },
    {
      dataIndex: 'resignations',
      title: t('report.headcount.col.resignations'),
      width: 90,
      align: 'center',
    },
    {
      dataIndex: 'net_change',
      title: t('report.headcount.col.netChange'),
      width: 85,
      align: 'center',
      render: (value: number) => {
        const v = Number(value || 0)
        return (
          <Text
            variant="body2"
            component="span"
            color={v > 0 ? 'success.main' : v < 0 ? 'error.main' : 'text.secondary'}
            sx={{ fontWeight: v !== 0 ? 600 : 400 }}
          >
            {v > 0 ? `+${v}` : v}
          </Text>
        )
      },
    },
    {
      dataIndex: 'turnover_rate',
      title: t('report.headcount.col.turnoverRate'),
      width: 95,
      align: 'center',
      render: (value: number) => {
        const v = Number(value || 0)
        return (
          <Tag color={v >= 15 ? 'error' : v > 0 ? 'warning' : 'default'}>
            {`${v.toFixed(1)}%`}
          </Tag>
        )
      },
    },
    {
      dataIndex: 'intern_count',
      title: t('report.headcount.col.intern'),
      width: 70,
      align: 'center',
    },
    {
      dataIndex: 'junior_count',
      title: t('report.headcount.col.junior'),
      width: 70,
      align: 'center',
    },
    {
      dataIndex: 'mid_count',
      title: t('report.headcount.col.mid'),
      width: 70,
      align: 'center',
    },
    {
      dataIndex: 'senior_count',
      title: t('report.headcount.col.senior'),
      width: 70,
      align: 'center',
    },
    {
      dataIndex: 'staff_count',
      title: t('report.headcount.col.staff'),
      width: 70,
      align: 'center',
    },
    {
      dataIndex: 'expert_count',
      title: t('report.headcount.col.expert'),
      width: 70,
      align: 'center',
    },
  ], [t])

  // Every column keeps its width, so a narrow window scrolls sideways instead of squeezing them.
  const scrollX = columns.reduce((sum, column) => sum + (Number(column.width) || 0), 0)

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
            { label: t('report.headcount.stat.totalNewHires'), value: totalNewHires, color: 'success' },
            { label: t('report.headcount.stat.totalResignations'), value: totalResignations, color: 'error' },
            { label: t('report.headcount.stat.seniorRatio'), value: `${seniorRatio}%`, color: 'info' },
          ]}
        />
      }
    >
      <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', minHeight: 0 }}>
        <Text variant="caption" color="text.secondary" sx={{ px: 1, pb: 1 }}>
          {t('report.headcount.note')}
        </Text>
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
        <Table<HeadcountNode>
          rowKey={rowKey}
          columns={columns}
          dataSource={tree}
          loading={isFetching}
          // The report shell scrolls, not the table body, so the header stays put with `sticky`.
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
