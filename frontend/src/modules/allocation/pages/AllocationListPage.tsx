import { useState, useMemo, useCallback, useEffect, SyntheticEvent } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useTranslation } from 'react-i18next'
import {
  Typography,
  Box,
  Button,
  TextField,
  InputAdornment,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Tabs,
  Tab,
  Chip,
  Alert,
  IconButton,
  Tooltip,
} from '@mui/material'
import { Add as AddIcon, Calculate as CalculateIcon, Edit as EditIcon, Refresh as RefreshIcon, Download as DownloadIcon, Warning as WarningIcon, RemoveCircle as LeaveIcon, Search as SearchIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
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

// Backend clamps page_size to this; these lookups need the full dataset.
const FULL_PAGE_SIZE = 1000

// How loud each gap is: too much work, none, or room for more.
const GAP_CHIP_COLOR: Record<AllocationState, 'error' | 'info' | 'warning'> = { over: 'error', idle: 'info', under: 'warning' }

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
      // For a period the backend's is_valid (every month exactly 100) is authoritative; the average alone can hide bad months.
      if (range.start !== range.end) return res.data
      return res.data.map((item: MonthlyAllocation) => ({ ...item, is_valid: item.total_pct === 100 }))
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

  const recalcMutation = useMutation({
    mutationFn: (r: MonthRange) => allocationApi.recalculate(r),
    onSuccess: () => {
      toast.success(t('allocation.toast.recalcDone'))
      invalidateAllocations()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.toast.recalcFailed'))),
  })

  const loading = monthlyFetching || recalcMutation.isPending

  const handleRecalculate = () => recalcMutation.mutate(range)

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

  const handleTabChange = (_event: SyntheticEvent, newValue: TabKey) => {
    setTab(newValue)
    setStateFilter('')
  }

  const getEmployeeAssignments = (employeeId: number) => {
    return assignments.filter(a => a.employee_id === employeeId && a.status === 'active')
  }

  const columns: GridColDef[] = useMemo(() => [
    { field: 'employee_name', headerName: t('allocation.column.employee'), width: 150 },
    {
      // Where the person was reported that month: the dimension the page is filtered by.
      field: 'department_name',
      headerName: t('allocation.column.department'),
      width: 140,
      renderCell: (params) => (
        <Typography variant="body2" color={params.value ? 'inherit' : 'text.disabled'}>
          {params.value || '—'}
        </Typography>
      ),
    },
    {
      field: 'total_pct',
      headerName: isPeriod ? t('allocation.column.totalPctAvg') : t('allocation.column.totalPct'),
      width: isPeriod ? 120 : 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip
            label={`${params.value}%`}
            color={params.value === 100 ? 'success' : params.value > 100 ? 'error' : params.value === 0 ? 'default' : 'warning'}
            size="small"
          />
        </Box>
      ),
    },
    {
      field: 'is_valid',
      headerName: t('common.label.status'),
      width: 80,
      renderCell: (params) => {
        const chip = (
          <Chip
            label={params.value ? t('allocation.status.normal') : t('allocation.status.abnormal')}
            color={params.value ? 'success' : 'warning'}
            size="small"
          />
        )
        const abnormal: MonthlyAllocation['abnormal_months'] = params.row.abnormal_months
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            {isPeriod && !params.value && abnormal?.length ? (
              <Tooltip title={abnormal.map(m => `${m.month}: ${m.total_pct}%`).join('; ')}>{chip}</Tooltip>
            ) : chip}
          </Box>
        )
      },
    },
    {
      field: 'projects',
      headerName: t('allocation.column.projectAllocation'),
      flex: 1,
      minWidth: 220,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', height: '100%', gap: 0.5, py: 0.5 }}>
          {params.value.map((p: MonthlyAllocation['projects'][number], idx: number) => (
            <Chip
              key={idx}
              label={`${p.project_name} ${p.percentage}%${p.role ? ` (${p.role})` : ''}`}
              size="small"
              variant="outlined"
            />
          ))}
        </Box>
      ),
    },
  ], [t, isPeriod])

  const issueColumns: GridColDef[] = useMemo(() => [
    { field: 'employee_name', headerName: t('allocation.column.employee'), width: 150 },
    {
      field: 'total_pct',
      headerName: t('allocation.column.totalPct'),
      width: 100,
      valueGetter: (value) => `${value}%`,
    },
    { field: 'issue_type', headerName: t('allocation.column.issueType'), width: 120 },
    ...(isPeriod ? [{
      field: 'months',
      headerName: t('allocation.column.abnormalMonths'),
      flex: 1,
      sortable: false,
      valueGetter: (value: { month: string; total_pct: number }[] | undefined) =>
        (value ?? []).map(m => `${m.month}: ${m.total_pct}%`).join('; '),
    } satisfies GridColDef] : []),
    { field: 'message', headerName: t('allocation.column.description'), flex: 1 },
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
            { header: t('common.label.status'), value: (r) => r.is_valid ? t('allocation.status.normal') : t('allocation.status.abnormal') },
            {
              header: t('allocation.column.projectAllocation'),
              value: (r) => r.projects.map((p) => `${p.project_name} ${p.percentage}%${p.role ? ` (${p.role})` : ''}`).join(', '),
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
            { header: t('allocation.column.issueType'), value: (r) => r.issue_type },
            ...(isPeriod ? [{
              header: t('allocation.column.abnormalMonths'),
              value: (r: AllocationValidationResult['issues'][number]) => (r.months ?? []).map((m) => `${m.month}: ${m.total_pct}%`).join('; '),
            }] : []),
            { header: t('allocation.column.description'), value: (r) => r.message },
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

  return (
    <>
      <ListPageShell
        actions={
          <>
            <Tooltip title={t('common.action.refresh')}>
              <IconButton size="small" onClick={invalidateAllocations} aria-label={t('common.action.refresh')}>
                <RefreshIcon fontSize="small" />
              </IconButton>
            </Tooltip>
            <Button variant="outlined" startIcon={<DownloadIcon />} onClick={handleExport} disabled={exporting}>{t('common.action.export')}</Button>
            {canEditAllocation && (
              <Button variant="outlined" startIcon={<CalculateIcon />} onClick={handleRecalculate} disabled={loading}>{t('allocation.action.recalculate')}</Button>
            )}
          </>
        }
        filters={
          <>
            <TextField
              size="small"
              placeholder={t('allocation.filter.searchName')}
              value={searchName}
              onChange={(e) => setSearchName(e.target.value)}
              sx={{ width: 180 }}
              slotProps={{ input: { startAdornment: (<InputAdornment position="start"><SearchIcon /></InputAdornment>) } }}
            />
            <MonthRangePicker label={t('common.monthRange.label')} value={range} onChange={setRange} />
            <DepartmentCascader
              multiple={false}
              size="small"
              minWidth={130}
              departments={departments}
              label={t('common.label.department')}
              value={filterDepartmentId ? Number(filterDepartmentId) : null}
              onChange={(id) => setFilterDepartmentId(id == null ? '' : String(id))}
            />
          </>
        }
      >
        <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', overflow: 'auto' }}>
          <Tabs value={tabShown} onChange={handleTabChange} sx={{ flexShrink: 0, mb: 2 }}>
            {gapsToday && <Tab value="scheduling" label={t('allocation.tab.scheduling')} />}
            <Tab value="all" label={t('allocation.tab.all')} />
            <Tab value="issues" label={t('allocation.tab.issues')} />
          </Tabs>
          {truncation && (
            <Alert severity="warning" sx={{ mb: 2, flexShrink: 0 }}>
              {t('common.message.dataTruncated', { shown: truncation.shown, total: truncation.total })}
            </Alert>
          )}
          {tabShown !== 'issues' && (validationResult?.invalid_count ?? 0) > 0 && (
            <Alert
              severity="warning"
              icon={<WarningIcon />}
              sx={{ mb: 2, flexShrink: 0 }}
              action={<Button color="inherit" size="small" onClick={() => setTab('issues')}>{t('allocation.tab.issues')}</Button>}
            >
              {t('allocation.alert.anomalies', { count: validationResult?.invalid_count ?? 0 })}
            </Alert>
          )}
          {tabShown === 'scheduling' && (
            <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap', flexShrink: 0, mb: 2 }}>
              <Typography variant="body2" color="text.secondary">
                {t('allocation.stat.scoped', { count: scoped.length })}
              </Typography>
              {ALLOCATION_STATES.map((s) => (
                <Tooltip key={s} title={t(`allocation.filter.stateOption.${s}`)}>
                  <Chip
                    size="small"
                    clickable
                    label={`${t(`allocation.stat.${s}`)} ${gapCounts[s]}`}
                    color={stateFilter === s ? GAP_CHIP_COLOR[s] : 'default'}
                    variant={stateFilter === s ? 'filled' : 'outlined'}
                    onClick={() => setStateFilter(stateFilter === s ? '' : s)}
                  />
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
              <Button variant="contained" startIcon={<AddIcon />} onClick={handleOpenJoinModal} sx={{ flex: 1 }}>
                {t('allocation.action.joinProject')}
              </Button>
            )}
            {canEditAllocation && rebalanceTargets.length >= 2 && (
              <Button variant="outlined" onClick={() => { setRebalanceShares(null); setRebalanceVisible(true) }} sx={{ flex: 1 }}>
                {t('allocation.action.rebalance')}
              </Button>
            )}
          </Box>
        )}

        <DetailSection title={t('allocation.drawer.currentProjects')}>
          {currentEmployeeAssignments.length === 0 ? (
            <Alert severity="info">{t('allocation.drawer.noProjects')}</Alert>
          ) : (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
              {currentEmployeeAssignments.map((a) => (
                <Box key={a.id} sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 1, px: 1.5, py: 1.25, border: '1px solid', borderColor: 'divider', borderRadius: '12px' }}>
                  <Box sx={{ flex: 1, minWidth: 0 }}>
                    <Typography variant="subtitle2">
                      {a.project?.name} {a.project?.code && `(${a.project?.code})`}
                    </Typography>
                    <Typography variant="body2" color="text.secondary">
                      {a.role && `${t('allocation.field.role', { role: a.role })} | `}
                      {isSingleProject ? t('allocation.field.allocationSingle') : t('allocation.field.allocation', { pct: a.allocation_pct })}
                    </Typography>
                    <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>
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
                    </Typography>
                    {(a.latest_tracking_note || a.tracking_note_count) && (
                      <Typography variant="caption" color="primary.main" sx={{ display: 'block', mt: 0.25 }}>
                        {t('project.members.trackingNotes')}: {a.latest_tracking_note || `(${a.tracking_note_count})`}
                      </Typography>
                    )}
                  </Box>
                  <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5, alignItems: 'flex-end' }}>
                    <Button
                      size="small"
                      startIcon={<EditIcon />}
                      onClick={() => setEditingAssignment({ assignment: a, tab: 0 })}
                    >
                      {t('project.members.editAndTrack')}
                    </Button>
                    {canRemoveAssignment && (
                      <Button size="small" color="error" startIcon={<LeaveIcon />} onClick={() => setRemoving(a)}>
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
      <Dialog open={rebalanceVisible} onClose={() => setRebalanceVisible(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('allocation.dialog.rebalance')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert severity="info">{t('allocation.dialog.employee', { name: selectedEmployee?.name })}</Alert>
            <ShareEditor rows={rebalanceRows} onChange={handleRebalanceShareChange} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setRebalanceVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleSaveRebalance} disabled={rebalanceMutation.isPending || !sharesValid(rebalanceRows)}>
            {t('common.action.save')}
          </Button>
        </DialogActions>
      </Dialog>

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
          <Alert severity="info">{t('allocation.history.noRecords')}</Alert>
        ) : (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
            {historyAssignments.map((a) => (
              <Box key={a.id} sx={{ px: 1.5, py: 1.25, border: '1px solid', borderColor: 'divider', borderRadius: '12px' }}>
                <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 1 }}>
                  <Box sx={{ minWidth: 0 }}>
                    <Typography variant="subtitle2">
                      {a.project?.name} {a.project?.code && `(${a.project?.code})`}
                    </Typography>
                    <Typography variant="body2" color="text.secondary">
                      {a.role && `${t('allocation.field.role', { role: a.role })} | `}
                      {a.status === 'active' && historyActiveCount === 1
                        ? t('allocation.field.allocationSingle')
                        : t('allocation.field.allocation', { pct: a.allocation_pct })}
                    </Typography>
                  </Box>
                  <Chip
                    label={a.status === 'active' ? t('common.status.active') : t('allocation.status.left')}
                    color={a.status === 'active' ? 'success' : 'default'}
                    size="small"
                  />
                </Box>
                <Box sx={{ mt: 1, display: 'flex', gap: 3 }}>
                  <Typography variant="caption" color="text.secondary">
                    {t('allocation.field.joinDate', { date: formatDate(a.join_date) })}
                  </Typography>
                  {a.leave_date && (
                    <Typography variant="caption" color="text.secondary">
                      {t('allocation.field.leaveDate', { date: formatDate(a.leave_date) })}
                    </Typography>
                  )}
                </Box>
                {a.notes && (
                  <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>
                    {t('allocation.field.notes', { notes: a.notes })}
                  </Typography>
                )}
              </Box>
            ))}
          </Box>
        )}
      </DetailDrawer>
    </>
  )
}
