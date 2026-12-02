import { useState, useMemo, useCallback, useEffect } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import { Alert, Button, Modal, Tabs, Tag, Tooltip } from 'antd'
import { AddIcon, DownloadIcon, EditIcon, LeaveIcon, RefreshIcon, WarningIcon } from '@/ui/icons'
import { FilterInput } from '@/components/antd/FilterControls'
import type { ColumnDef } from '@/components/table/types'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { dateOnly, formatDate } from '@/utils/date'
import { exportToExcel } from '@/utils/importFile'
import { ALLOCATION_STATES, parseAllocationState, type AllocationState } from '../allocationState'
import { allocationApi, type MonthlyAllocation, type ProjectAssignment, type AllocationValidationResult, type RebalanceRequest } from '../api'
import { JoinProjectDialog } from '../components/JoinProjectDialog'
import { ShareEditor } from '../components/ShareEditor'
import { sharesValid, type ShareRow } from '../components/shares'
import { departmentApi, type Department } from '@/modules/organization/api'
import { useToast, DataTable, ListPageShell, DepartmentCascader, MonthRangePicker, DetailDrawer, DetailSection, type MonthRange, DEFAULT_PAGE_SIZE } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { RemoveAssignmentDialog } from '../components/RemoveAssignmentDialog'
import { AssignmentProfileDialog } from '../components/AssignmentProfileDialog'
import { apiErrorMessage } from '@/utils/apiError'
import { issueDescription, issueTypeLabel } from '../issueText'
import { Box, Text } from '@/ui'
import { listJoin } from '@/utils/list'

// Backend clamps page_size to this; these lookups need the full dataset.
const FULL_PAGE_SIZE = 1000

// How loud each gap is: too much work, none, or room for more. MUI's `info` is antd's `processing` tag.
const GAP_CHIP_COLOR: Record<AllocationState, 'error' | 'processing' | 'warning'> = { over: 'error', idle: 'processing', under: 'warning' }

// A row of a card in the drawer, and the filter chips above the gap list.
const CARD_ROW = { px: 1.5, py: 1.25, border: '1px solid', borderColor: 'divider', borderRadius: '12px' }
const ALERT_SPACING = { marginBottom: 16, flexShrink: 0 } as const

// ids of the department with the given id and all of its descendants
function collectDepartmentIds(tree: Department[], rootId: number): Set<number> {
  const ids = new Set<number>()
  const add = (node: Department) => {
    ids.add(node.id)
    node.children?.forEach(add)
  }
  const find = (nodes: Department[]): Department | undefined => {
    for (const n of nodes) {
      if (n.id === rootId) return n
      const hit = n.children && find(n.children)
      if (hit) return hit
    }
    return undefined
  }
  const root = find(tree)
  if (root) add(root)
  return ids
}

// editable shares keyed to the set they were derived from, so defaults reset when the set changes
interface SharesState {
  key: string
  values: number[]
}

// 待调度 is the gap list ("who can take work today"), 全部人员 the old full list, 异常列表 the validation issues.
type TabKey = 'scheduling' | 'all' | 'issues'

export function AllocationListPage() {
  const { t } = useTranslation()
  const [range, setRange] = useState<MonthRange>(() => {
    const cur = dayjs().format('YYYY-MM')
    return { start: cur, end: cur }
  })
  const isPeriod = range.start !== range.end
  // The server only fills today_state for a range that covers today, so the gap list exists only there; every other
  // month is browsed on 全部人员.
  const todayMonth = dayjs().format('YYYY-MM')
  const gapsToday = range.start <= todayMonth && todayMonth <= range.end
  const [filterDepartmentId, setFilterDepartmentId] = useState<string>('')
  const [searchName, setSearchName] = useState('')
  // Who is over, idle or under 100% now: the same measure as the dashboard, which links here with ?state=
  const [searchParams] = useSearchParams()
  const [stateFilter, setStateFilter] = useState<AllocationState | ''>(() => parseAllocationState(searchParams.get('state')))
  // The page opens on the people to schedule — idle, over or under 100% today — and keeps the full list one tab away:
  // a name search for someone at exactly 100% must not come back empty.
  const [tab, setTab] = useState<TabKey>('scheduling')

  // 员工操作相关状态
  const [selectedEmployee, setSelectedEmployee] = useState<{ id: number; name: string } | null>(null)
  const [operationDrawerOpen, setOperationDrawerOpen] = useState(false)
  const [joinModalVisible, setJoinModalVisible] = useState(false)
  // The assignment being taken off its project ("it ended" or "assigned by mistake")
  const [removing, setRemoving] = useState<ProjectAssignment | null>(null)
  const [editingAssignment, setEditingAssignment] = useState<{ assignment: ProjectAssignment; tab: 0 | 1 } | null>(null)

  // 历史查看相关状态
  const [historyEmployee, setHistoryEmployee] = useState<{ id: number; name: string } | null>(null)
  const [historyDrawerOpen, setHistoryDrawerOpen] = useState(false)

  const [rebalanceVisible, setRebalanceVisible] = useState(false)
  const [rebalanceShares, setRebalanceShares] = useState<SharesState | null>(null)

  const toast = useToast()
  const queryClient = useQueryClient()
  const canEditAllocation = useAuthStore(s => s.hasPermission)('allocation:edit')
  const canWithdrawAllocation = useAuthStore(s => s.hasPermission)('allocation:withdraw')
  // Either way out of an assignment: "it ended" (allocation:edit) or "assigned by mistake" (allocation:withdraw)
  const canRemoveAssignment = canEditAllocation || canWithdrawAllocation

  const { data: monthlyData, isFetching: monthlyFetching, isError: monthlyError } = useQuery({
    queryKey: ['allocations', 'monthly', range.start, range.end],
    queryFn: async () => {
      const res = await allocationApi.getMonthlyAllocations(range)
      if (!res.success || !res.data) return []
      // Shown as calculated: over-allocation (e.g. 200%) is an anomaly, not something to hide.
      return res.data
    },
  })

  const { data: anomaliesData } = useQuery({
    queryKey: ['allocations', 'anomalies', range.start, range.end],
    queryFn: () => allocationApi.getAllocationAnomalies(range),
  })
  const validationResult = anomaliesData?.success ? anomaliesData.data : null

  const { data: assignmentsData } = useQuery({
    queryKey: ['allocations', 'assignments', { status: 'active' }],
    queryFn: () => allocationApi.listAssignments({ status: 'active', page_size: FULL_PAGE_SIZE }),
    enabled: tab !== 'issues',
  })
  const assignments = useMemo(() => (assignmentsData?.success ? assignmentsData.data.items : []), [assignmentsData])

  // The departments the filter expands a parent with. Reading them needs allocation:view only, not employee records.
  const { data: departmentsData } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: departmentApi.tree,
  })
  const departments = useMemo(
    () => (departmentsData?.success ? departmentsData.data.departments : []),
    [departmentsData],
  )

  const { data: historyData, isFetching: historyLoading, isError: historyError } = useQuery({
    queryKey: ['allocations', 'assignments', { employee_id: historyEmployee?.id }],
    queryFn: () => allocationApi.listAssignments({ employee_id: historyEmployee!.id, page_size: FULL_PAGE_SIZE }),
    enabled: historyDrawerOpen && !!historyEmployee,
  })
  const historyAssignments = historyData?.success ? historyData.data.items : []

  useEffect(() => {
    if (monthlyError) toast.error(t('allocation.toast.loadFailed'))
  }, [monthlyError, toast, t])
  useEffect(() => {
    if (historyError) toast.error(t('allocation.toast.historyFailed'))
  }, [historyError, toast, t])

  // Everyone the page is about, before the gap filter: the counts above the gap list come from it, so picking a
  // state never changes the numbers that led there.
  const scoped = useMemo(() => {
    const keyword = searchName.trim().toLowerCase()
    const data = (monthlyData ?? []).filter(a => !keyword || a.employee_name.toLowerCase().includes(keyword))
    if (!filterDepartmentId) return data
    // A parent department matches everyone in its sub-departments too, on the department each month ended in — not on
    // where the person sits today.
    const scopeIds = collectDepartmentIds(departments, Number(filterDepartmentId))
    return data.filter(a => a.department_id != null && scopeIds.has(a.department_id))
  }, [monthlyData, departments, filterDepartmentId, searchName])

  // Anyone at exactly 100% has no state — there is nothing to schedule for them — so the gap list is the rows the
  // server gave a state to. The state is the server's, for today: the dashboard counted the same one it links here with.
  const allocations = useMemo(
    () => scoped.filter(a => !!a.today_state && (!stateFilter || a.today_state === stateFilter)),
    [scoped, stateFilter],
  )

  const gapCounts = useMemo(() => {
    const counts: Record<AllocationState, number> = { over: 0, idle: 0, under: 0 }
    for (const a of scoped) if (a.today_state) counts[a.today_state] += 1
    return counts
  }, [scoped])

  const tabShown: TabKey = tab === 'scheduling' && !gapsToday ? 'all' : tab
  const rows = tabShown === 'scheduling' ? allocations : scoped

  // The assignments are loaded with FULL_PAGE_SIZE: warn if the backend cap cut them short.
  const truncation = assignmentsData?.success && assignmentsData.data.total > assignmentsData.data.items.length
    ? { shown: assignmentsData.data.items.length, total: assignmentsData.data.total }
    : null

  const invalidateAllocations = () => queryClient.invalidateQueries({ queryKey: ['allocations'] })

  const loading = monthlyFetching

  const handleOpenOperationDrawer = useCallback((employeeId: number, employeeName: string) => {
    setSelectedEmployee({ id: employeeId, name: employeeName })
    setOperationDrawerOpen(true)
  }, [])

  const handleOpenJoinModal = () => setJoinModalVisible(true)

  const rebalanceMutation = useMutation({
    mutationFn: (data: RebalanceRequest) => allocationApi.rebalance(data),
    onSuccess: () => {
      toast.success(t('allocation.toast.rebalanceSuccess'))
      setRebalanceVisible(false)
      invalidateAllocations()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.toast.rebalanceFailed'))),
  })

  const handleSaveRebalance = () => {
    if (!selectedEmployee || !sharesValid(rebalanceRows)) return
    rebalanceMutation.mutate({
      employee_id: selectedEmployee.id,
      shares: rebalanceRows.map(r => ({ assignment_id: r.key, allocation_pct: r.pct })),
    })
  }

  const handleViewHistory = useCallback((employeeId: number, employeeName: string) => {
    setHistoryEmployee({ id: employeeId, name: employeeName })
    setHistoryDrawerOpen(true)
  }, [])

  const handleTabChange = (next: TabKey) => {
    setTab(next)
    setStateFilter('')
  }

  const getEmployeeAssignments = (employeeId: number) => {
    return assignments.filter(a => a.employee_id === employeeId && a.status === 'active')
  }

  const columns: ColumnDef[] = useMemo(() => [
    { field: 'employee_name', headerName: t('allocation.column.employee'), width: 150 },
    {
      // Where the person was reported that month: the dimension the page is filtered by.
      field: 'department_name',
      headerName: t('allocation.column.department'),
      width: 140,
      renderCell: (params) => (
        <Text variant="body2" color={params.value ? 'inherit' : 'text.disabled'}>
          {params.value || '—'}
        </Text>
      ),
    },
    {
      field: 'total_pct',
      headerName: isPeriod ? t('allocation.column.totalPctAvg') : t('allocation.column.totalPct'),
      width: isPeriod ? 120 : 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tag
            color={params.value === 100 ? 'success' : params.value > 100 ? 'error' : params.value === 0 ? 'default' : 'warning'}
          >
            {`${params.value}%`}
          </Tag>
        </Box>
      ),
    },
    {
      field: 'projects',
      headerName: t('allocation.column.projectAllocation'),
      flex: 1,
      minWidth: 220,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', height: '100%', gap: 0.5, py: 0.5 }}>
          {params.value.map((p: MonthlyAllocation['projects'][number], idx: number) => (
            <Tag key={idx} variant="outlined">
              {`${p.project_name} ${p.percentage}%${p.role ? ` (${p.role})` : ''}`}
            </Tag>
          ))}
        </Box>
      ),
    },
  ], [t, isPeriod])

  const issueColumns: ColumnDef[] = useMemo(() => [
    { field: 'employee_name', headerName: t('allocation.column.employee'), width: 150 },
    {
      field: 'total_pct',
      headerName: t('allocation.column.totalPct'),
      width: 100,
      valueGetter: (value) => `${value}%`,
    },
    { field: 'issue_type', headerName: t('allocation.column.issueType'), width: 120, valueGetter: (value) => issueTypeLabel(t, value) },
    ...(isPeriod ? [{
      field: 'months',
      headerName: t('allocation.column.abnormalMonths'),
      flex: 1,
      sortable: false,
      valueGetter: (value: { month: string; total_pct: number }[] | undefined) =>
        (value ?? []).map(m => `${m.month}: ${m.total_pct}%`).join('; '),
    } satisfies ColumnDef] : []),
    { field: 'message', headerName: t('allocation.column.description'), flex: 1, valueGetter: (_value, row) => issueDescription(t, row) },
  ], [t, isPeriod])

  const currentEmployeeAssignments = selectedEmployee ? getEmployeeAssignments(selectedEmployee.id) : []

  const projectLabel = (a: ProjectAssignment) => a.project?.name ?? `#${a.project_id}`

  // rebalance dialog: all current assignments that are not already scheduled to end
  const today = dayjs().format('YYYY-MM-DD')
  const rebalanceTargets = currentEmployeeAssignments.filter(a => !a.planned_leave || dateOnly(a.planned_leave) > today)
  const rebalanceKey = rebalanceTargets.map(a => a.id).join(',')
  const rebalanceValues = rebalanceShares && rebalanceShares.key === rebalanceKey
    ? rebalanceShares.values
    : rebalanceTargets.map(a => a.allocation_pct)
  const rebalanceRows: ShareRow[] = rebalanceTargets.map((a, i) => ({ key: a.id, label: projectLabel(a), pct: rebalanceValues[i] }))
  const handleRebalanceShareChange = (key: number, pct: number) => {
    setRebalanceShares({ key: rebalanceKey, values: rebalanceRows.map(r => (r.key === key ? pct : r.pct)) })
  }
  const isSingleProject = currentEmployeeAssignments.length === 1
  const historyActiveCount = historyAssignments.filter(a => a.status === 'active').length
  const [exporting, setExporting] = useState(false)

  const handleExport = async () => {
    setExporting(true)
    try {
      const rangeStr = isPeriod ? `${range.start}_${range.end}` : range.start
      if (tabShown !== 'issues') {
        await exportToExcel(
          `allocations_${rangeStr}.xlsx`,
          [
            { header: t('allocation.column.employee'), value: (r) => r.employee_name },
            { header: t('allocation.column.department'), value: (r) => r.department_name ?? '' },
            { header: isPeriod ? t('allocation.column.totalPctAvg') : t('allocation.column.totalPct'), value: (r) => `${r.total_pct}%` },
            {
              header: t('allocation.column.projectAllocation'),
              value: (r) => listJoin(r.projects.map((p) => `${p.project_name} ${p.percentage}%${p.role ? ` (${p.role})` : ''}`)),
            },
          ],
          rows,
        )
      } else {
        await exportToExcel(
          `allocation_issues_${rangeStr}.xlsx`,
          [
            { header: t('allocation.column.employee'), value: (r) => r.employee_name },
            { header: t('allocation.column.totalPct'), value: (r) => `${r.total_pct}%` },
            { header: t('allocation.column.issueType'), value: (r) => issueTypeLabel(t, r.issue_type) },
            ...(isPeriod ? [{
              header: t('allocation.column.abnormalMonths'),
              value: (r: AllocationValidationResult['issues'][number]) => (r.months ?? []).map((m) => `${m.month}: ${m.total_pct}%`).join('; '),
            }] : []),
            { header: t('allocation.column.description'), value: (r) => issueDescription(t, r) },
          ],
          validationResult?.issues ?? [],
        )
      }
    } catch (e) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setExporting(false)
    }
  }

  // The tabs are the page's three lists; 待调度 exists only for a range that covers today.
  const tabItems = [
    ...(gapsToday ? [{ key: 'scheduling', label: t('allocation.tab.scheduling') }] : []),
    { key: 'all', label: t('allocation.tab.all') },
    { key: 'issues', label: t('allocation.tab.issues') },
  ]

  return (
    <>
      <ListPageShell
        actions={
          <>
            <Tooltip title={t('common.action.refresh')}>
              <Button
                type="text"
                size="small"
                icon={<RefreshIcon aria-hidden />}
                aria-label={t('common.action.refresh')}
                onClick={invalidateAllocations}
              />
            </Tooltip>
            <Button icon={<DownloadIcon aria-hidden />} onClick={handleExport} disabled={exporting}>{t('common.action.export')}</Button>
          </>
        }
        filters={
          <>
            <FilterInput
              label={t('allocation.filter.searchName')}
              size="small"
              value={searchName}
              onChange={(e) => setSearchName(e.target.value)}
              style={{ width: 180 }}
            />
            <MonthRangePicker label={t('common.monthRange.label')} value={range} onChange={setRange} />
            <DepartmentCascader
              multiple={false}
              width={200}
              departments={departments}
              label={t('common.label.department')}
              prefix={t('common.label.department')}
              value={filterDepartmentId ? Number(filterDepartmentId) : null}
              onChange={(id) => setFilterDepartmentId(id == null ? '' : String(id))}
            />
          </>
        }
      >
        <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', overflow: 'auto' }}>
          <Tabs
            activeKey={tabShown}
            onChange={(key) => handleTabChange(key as TabKey)}
            items={tabItems}
            style={{ flexShrink: 0, marginBottom: 16 }}
          />
          {truncation && (
            <Alert
              type="warning"
              showIcon
              style={ALERT_SPACING}
              title={t('common.message.dataTruncated', { shown: truncation.shown, total: truncation.total })}
            />
          )}
          {/* The month's validation count belongs to the full list: on 待调度 the counts beside the chips are today's
              states, and the month scales an under-100% total up to 100% (a lone 35% assignment reads 100% there) while
              today's state uses the raw sum, so the two numbers would sit side by side and never add up. */}
          {tabShown === 'all' && (validationResult?.invalid_count ?? 0) > 0 && (
            <Alert
              type="warning"
              showIcon
              icon={<WarningIcon aria-hidden />}
              style={ALERT_SPACING}
              action={<Button type="text" size="small" onClick={() => setTab('issues')}>{t('allocation.tab.issues')}</Button>}
              title={t('allocation.alert.anomalies', { count: validationResult?.invalid_count ?? 0 })}
            />
          )}
          {tabShown === 'scheduling' && (
            <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', flexShrink: 0, mb: 2 }}>
              <Text variant="body2" color="text.secondary">
                {t('allocation.stat.scoped', { count: scoped.length })}
              </Text>
              {ALLOCATION_STATES.map((s) => (
                <Tooltip key={s} title={t(`allocation.filter.stateOption.${s}`)}>
                  <Tag
                    role="button"
                    tabIndex={0}
                    aria-pressed={stateFilter === s}
                    color={stateFilter === s ? GAP_CHIP_COLOR[s] : undefined}
                    variant={stateFilter === s ? 'filled' : 'outlined'}
                    style={{ cursor: 'pointer', marginInlineEnd: 0 }}
                    onClick={() => setStateFilter(stateFilter === s ? '' : s)}
                    onKeyDown={(event) => {
                      if (event.key !== 'Enter' && event.key !== ' ') return
                      event.preventDefault()
                      setStateFilter(stateFilter === s ? '' : s)
                    }}
                  >
                    {`${t(`allocation.stat.${s}`)} ${gapCounts[s]}`}
                  </Tag>
                </Tooltip>
              ))}
            </Box>
          )}
          <Box sx={{ flex: 1, minHeight: 280 }}>
            {tabShown !== 'issues' ? (
              <DataTable
                rows={rows}
                columns={columns}
                getRowId={(row) => row.employee_id}
                onRowClick={({ row }) => handleOpenOperationDrawer(row.employee_id, row.employee_name)}
                initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
                loading={loading}
                localeText={{ noRowsLabel: tabShown === 'scheduling' ? t('allocation.message.noGapsToday') : t('common.message.noRecords') }}
              />
            ) : (
              <DataTable
                rows={validationResult?.issues || []}
                columns={issueColumns}
                getRowId={(row: AllocationValidationResult['issues'][number]) => row.employee_id}
                initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
                loading={loading}
              />
            )}
          </Box>
        </Box>
      </ListPageShell>

      {/* Operation Drawer */}
      <DetailDrawer
        open={operationDrawerOpen}
        onClose={() => setOperationDrawerOpen(false)}
        title={t('allocation.drawer.projectAssignment', { name: selectedEmployee?.name })}
        size="sm"
      >
        {(canEditAllocation || rebalanceTargets.length >= 2) && (
          <Box sx={{ display: 'flex', gap: 1, mb: 3 }}>
            {canEditAllocation && (
              <Button type="primary" icon={<AddIcon aria-hidden />} onClick={handleOpenJoinModal} style={{ flex: 1 }}>
                {t('allocation.action.joinProject')}
              </Button>
            )}
            {canEditAllocation && rebalanceTargets.length >= 2 && (
              <Button onClick={() => { setRebalanceShares(null); setRebalanceVisible(true) }} style={{ flex: 1 }}>
                {t('allocation.action.rebalance')}
              </Button>
            )}
          </Box>
        )}

        <DetailSection title={t('allocation.drawer.currentProjects')}>
          {currentEmployeeAssignments.length === 0 ? (
            <Alert type="info" showIcon title={t('allocation.drawer.noProjects')} />
          ) : (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
              {currentEmployeeAssignments.map((a) => (
                <Box key={a.id} sx={{ ...CARD_ROW, display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 1 }}>
                  <Box sx={{ flex: 1, minWidth: 0 }}>
                    <Text variant="subtitle2">
                      {a.project?.name} {a.project?.code && `(${a.project?.code})`}
                    </Text>
                    <Text variant="body2" color="text.secondary">
                      {a.role && `${t('allocation.field.role', { role: a.role })} | `}
                      {isSingleProject ? t('allocation.field.allocationSingle') : t('allocation.field.allocation', { pct: a.allocation_pct })}
                    </Text>
                    <Text variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                      {t('allocation.field.joinDate', { date: formatDate(a.join_date) })}
                      {[
                        ...(a.project_certifications || []).map((c) => c.level),
                        ...(a.client_certifications || []).map((c) => c.level),
                      ].length > 0
                        ? ` · ${t('project.members.certifications')}: ${[
                            ...(a.project_certifications || []).map((c) => c.level),
                            ...(a.client_certifications || []).map((c) => c.level),
                          ].join('/')}`
                        : ''}
                      {a.business_domain ? ` · ${a.business_domain}` : ''}
                    </Text>
                    {(a.latest_tracking_note || a.tracking_note_count) && (
                      <Text variant="caption" color="primary.main" sx={{ display: 'block', mt: 0.25 }}>
                        {t('project.members.trackingNotes')}: {a.latest_tracking_note || `(${a.tracking_note_count})`}
                      </Text>
                    )}
                  </Box>
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, alignItems: 'flex-end' }}>
                    <Button
                      size="small"
                      icon={<EditIcon aria-hidden />}
                      onClick={() => setEditingAssignment({ assignment: a, tab: 0 })}
                    >
                      {t('project.members.editAndTrack')}
                    </Button>
                    {canRemoveAssignment && (
                      <Button size="small" type="text" danger icon={<LeaveIcon aria-hidden />} onClick={() => setRemoving(a)}>
                        {t('allocation.action.leave')}
                      </Button>
                    )}
                  </Box>
                </Box>
              ))}
            </Box>
          )}
        </DetailSection>

        <Box sx={{ mt: 2 }}>
          <Button
            size="small"
            onClick={() => {
              if (!selectedEmployee) return
              setOperationDrawerOpen(false)
              handleViewHistory(selectedEmployee.id, selectedEmployee.name)
            }}
          >
            {t('allocation.drawer.allRecords')}
          </Button>
        </Box>
      </DetailDrawer>

      <JoinProjectDialog
        employee={joinModalVisible ? selectedEmployee : null}
        onClose={() => setJoinModalVisible(false)}
        onDone={() => setJoinModalVisible(false)}
      />

      {/* Rebalance Dialog */}
      <Modal
        open={rebalanceVisible}
        title={t('allocation.dialog.rebalance')}
        width={640}
        onCancel={() => setRebalanceVisible(false)}
        footer={[
          <Button key="cancel" onClick={() => setRebalanceVisible(false)}>{t('common.action.cancel')}</Button>,
          <Button
            key="ok"
            type="primary"
            onClick={handleSaveRebalance}
            disabled={rebalanceMutation.isPending || !sharesValid(rebalanceRows)}
          >
            {t('common.action.save')}
          </Button>,
        ]}
      >
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Alert type="info" showIcon title={t('allocation.dialog.employee', { name: selectedEmployee?.name })} />
          <ShareEditor rows={rebalanceRows} onChange={handleRebalanceShareChange} />
        </Box>
      </Modal>

      <AssignmentProfileDialog
        assignment={editingAssignment?.assignment ?? null}
        employeeName={selectedEmployee?.name || historyEmployee?.name}
        initialTab={editingAssignment?.tab ?? 0}
        onClose={() => setEditingAssignment(null)}
      />

      <RemoveAssignmentDialog assignment={removing} onClose={() => setRemoving(null)} onDone={() => setRemoving(null)} />

      {/* History Drawer */}
      <DetailDrawer
        open={historyDrawerOpen}
        onClose={() => setHistoryDrawerOpen(false)}
        title={t('allocation.drawer.historyTitle', { name: historyEmployee?.name })}
        loading={historyLoading}
      >
        {historyAssignments.length === 0 ? (
          <Alert type="info" showIcon title={t('allocation.history.noRecords')} />
        ) : (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
            {historyAssignments.map((a) => (
              <Box key={a.id} sx={CARD_ROW}>
                <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 1 }}>
                  <Box sx={{ minWidth: 0 }}>
                    <Text variant="subtitle2">
                      {a.project?.name} {a.project?.code && `(${a.project?.code})`}
                    </Text>
                    <Text variant="body2" color="text.secondary">
                      {a.role && `${t('allocation.field.role', { role: a.role })} | `}
                      {a.status === 'active' && historyActiveCount === 1
                        ? t('allocation.field.allocationSingle')
                        : t('allocation.field.allocation', { pct: a.allocation_pct })}
                    </Text>
                  </Box>
                  <Tag color={a.status === 'active' ? 'success' : 'default'}>
                    {a.status === 'active' ? t('common.status.active') : t('allocation.status.left')}
                  </Tag>
                </Box>
                <Box sx={{ mt: 1, display: 'flex', gap: 3 }}>
                  <Text variant="caption" color="text.secondary">
                    {t('allocation.field.joinDate', { date: formatDate(a.join_date) })}
                  </Text>
                  {a.leave_date && (
                    <Text variant="caption" color="text.secondary">
                      {t('allocation.field.leaveDate', { date: formatDate(a.leave_date) })}
                    </Text>
                  )}
                </Box>
                {a.notes && (
                  <Text variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>
                    {t('allocation.field.notes', { notes: a.notes })}
                  </Text>
                )}
              </Box>
            ))}
          </Box>
        )}
      </DetailDrawer>
    </>
  )
}
