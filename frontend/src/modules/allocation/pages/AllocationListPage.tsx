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
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  IconButton,
  Tooltip,
} from '@mui/material'
import { Add as AddIcon, Calculate as CalculateIcon, Edit as EditIcon, Refresh as RefreshIcon, Download as DownloadIcon, Warning as WarningIcon, RemoveCircle as LeaveIcon, Search as SearchIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { dateOnly, formatDate } from '@/utils/date'
import { exportToExcel } from '@/utils/importFile'
import { ALLOCATION_STATES, allocationStateOf, isHeldOn, parseAllocationState, type AllocationState } from '../allocationState'
import { allocationApi, type MonthlyAllocation, type ProjectAssignment, type CreateAssignmentRequest, type AllocationValidationResult, type RebalanceRequest } from '../api'
import { ShareEditor } from '../components/ShareEditor'
import { evenSplit, sharesValid, type ShareRow } from '../components/shares'
import { employeeApi } from '@/modules/employee/api'
import { projectApi } from '@/modules/project/api'
import { departmentApi, type Department } from '@/modules/organization/api'
import { useToast, DataTable, ListPageShell, PageStats, DepartmentCascader, MonthRangePicker, DetailDrawer, DetailSection, type MonthRange, DEFAULT_PAGE_SIZE } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { RemoveAssignmentDialog } from '../components/RemoveAssignmentDialog'
import { AssignmentProfileDialog } from '../components/AssignmentProfileDialog'
import { apiErrorMessage } from '@/utils/apiError'

// Backend clamps page_size to this; these lookups need the full dataset.
const FULL_PAGE_SIZE = 1000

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

// existing assignments whose time range overlaps [joinDate, ∞) (half-open; touching ends don't overlap)
function overlappingAssignments(existing: ProjectAssignment[], joinDate: string): ProjectAssignment[] {
  if (!joinDate) return []
  return existing.filter(a => {
    const end = a.planned_leave || a.leave_date
    return !end || joinDate < dateOnly(end)
  })
}

// editable shares keyed to the set they were derived from, so defaults reset when the set changes
interface SharesState {
  key: string
  values: number[]
}

export function AllocationListPage() {
  const { t } = useTranslation()
  const [range, setRange] = useState<MonthRange>(() => {
    const cur = dayjs().format('YYYY-MM')
    return { start: cur, end: cur }
  })
  const isPeriod = range.start !== range.end
  const [filterDepartmentId, setFilterDepartmentId] = useState<string>('')
  const [searchName, setSearchName] = useState('')
  // Who is over, idle or under 100% now: the same measure as the dashboard, which links here with ?state=
  const [searchParams] = useSearchParams()
  const [stateFilter, setStateFilter] = useState<AllocationState | ''>(() => parseAllocationState(searchParams.get('state')))
  const [activeTab, setActiveTab] = useState(0)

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

  const [joinShares, setJoinShares] = useState<SharesState | null>(null)
  const [rebalanceVisible, setRebalanceVisible] = useState(false)
  const [rebalanceShares, setRebalanceShares] = useState<SharesState | null>(null)

  const [formData, setFormData] = useState({
    project_id: '',
    role: '',
    join_date: '',
    allocation_pct: 100,
  })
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
    enabled: activeTab === 0,
  })
  const assignments = useMemo(() => (assignmentsData?.success ? assignmentsData.data.items : []), [assignmentsData])

  // People and projects as pickers need them: this page works for roles that may see allocations but not read
  // employee or project records.
  const { data: employeesData } = useQuery({
    queryKey: ['employees', 'options', 'active'],
    queryFn: () => employeeApi.options({ status: 'active', limit: 5000 }),
  })

  const { data: projectsData } = useQuery({
    queryKey: ['projects', 'options', 'active'],
    queryFn: () => projectApi.options({ status: 'active', limit: 5000 }),
  })
  const projects = projectsData?.success ? projectsData.data : []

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

  // The total of each person's current assignments, as the dashboard counts them: a project they join later does not
  // count yet, so someone whose only assignment starts next year is idle now.
  const currentTotals = useMemo(() => {
    const totals = new Map<number, number>()
    const today = dayjs().format('YYYY-MM-DD')
    for (const a of assignments) {
      if (!isHeldOn(a.join_date, today)) continue
      totals.set(a.employee_id, (totals.get(a.employee_id) ?? 0) + a.allocation_pct)
    }
    return totals
  }, [assignments])

  const allocations = useMemo(() => {
    const keyword = searchName.trim().toLowerCase()
    const data = (monthlyData ?? [])
      .filter(a => !keyword || a.employee_name.toLowerCase().includes(keyword))
      .filter(a => !stateFilter || allocationStateOf(currentTotals.get(a.employee_id) ?? 0) === stateFilter)
    if (!filterDepartmentId) return data
    // A parent department matches everyone in its sub-departments too.
    const scopeIds = collectDepartmentIds(departments, Number(filterDepartmentId))
    const employees = employeesData?.success ? employeesData.data : []
    const deptEmployeeIds = new Set(
      employees
        .filter(e => e.department_ids.some(id => scopeIds.has(id)))
        .map(e => e.id)
    )
    return data.filter(a => deptEmployeeIds.has(a.employee_id))
  }, [monthlyData, employeesData, departments, filterDepartmentId, searchName, stateFilter, currentTotals])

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

  const handleOpenJoinModal = () => {
    setFormData({ project_id: '', role: '', join_date: dayjs().format('YYYY-MM-DD'), allocation_pct: 100 })
    setJoinShares(null)
    setJoinModalVisible(true)
  }

  const joinMutation = useMutation({
    mutationFn: (data: CreateAssignmentRequest) => allocationApi.createAssignment(data),
    onSuccess: () => {
      toast.success(t('allocation.toast.joinSuccess'))
      setJoinModalVisible(false)
      setFormData({ project_id: '', role: '', join_date: '', allocation_pct: 100 })
      invalidateAllocations()
    },
    onError: (e: unknown) => {
      // The server says which earlier, ended assignment the new period clashes with; say it in the user's language.
      const details = (e as { response?: { data?: { error?: { details?: Record<string, string> } } } })?.response?.data?.error?.details
      if (details?.reason === 'overlaps_ended_assignment') {
        toast.error(t('allocation.remove.overlapsEnded', { project: details.project, from: formatDate(details.join_date), to: formatDate(details.end_date) }))
      } else {
        toast.error(apiErrorMessage(e, t('allocation.toast.joinFailed')))
      }
    },
  })

  const handleJoinProject = () => {
    if (!selectedEmployee || !formData.project_id || !formData.join_date) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    const base = {
      employee_id: selectedEmployee.id,
      project_id: Number(formData.project_id),
      join_date: formData.join_date,
      role: formData.role || undefined,
    }
    if (joinOverlap.length === 0) {
      joinMutation.mutate({ ...base, allocation_pct: 100 })
      return
    }
    if (!sharesValid(joinRows)) return
    joinMutation.mutate({
      ...base,
      allocation_pct: joinRows[0].pct,
      rebalance: joinRows.slice(1).map(r => ({ assignment_id: r.key, allocation_pct: r.pct })),
    })
  }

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

  const handleTabChange = (_event: SyntheticEvent, newValue: number) => {
    setActiveTab(newValue)
  }

  const getEmployeeAssignments = (employeeId: number) => {
    return assignments.filter(a => a.employee_id === employeeId && a.status === 'active')
  }

  const columns: GridColDef[] = useMemo(() => [
    { field: 'employee_name', headerName: t('allocation.column.employee'), width: 150 },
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
    ...(canEditAllocation ? [{
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 56,
      sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title={t('allocation.action.projectOps')}>
            <IconButton
              size="small"
              color="primary"
              onClick={() => handleOpenOperationDrawer(params.row.employee_id, params.row.employee_name)}
            >
              <AddIcon fontSize="small" />
            </IconButton>
          </Tooltip>
        </Box>
      ),
    } satisfies GridColDef] : []),
  ], [t, isPeriod, canEditAllocation, handleOpenOperationDrawer])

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

  // join dialog: new project is always row 0, followed by the overlapping existing assignments
  const joinOverlap = overlappingAssignments(currentEmployeeAssignments, formData.join_date)
  const joinKey = joinOverlap.map(a => a.id).join(',')
  const joinValues = joinShares && joinShares.key === joinKey ? joinShares.values : evenSplit(joinOverlap.length + 1)
  const newProjectName = projects.find(p => String(p.id) === formData.project_id)?.name ?? t('allocation.shares.newProject')
  const joinRows: ShareRow[] = [
    { key: 0, label: newProjectName, pct: joinValues[0] },
    ...joinOverlap.map((a, i) => ({ key: a.id, label: projectLabel(a), pct: joinValues[i + 1] })),
  ]
  const handleJoinShareChange = (key: number, pct: number) => {
    setJoinShares({ key: joinKey, values: joinRows.map(r => (r.key === key ? pct : r.pct)) })
  }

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
      if (activeTab === 0) {
        await exportToExcel(
          `allocations_${rangeStr}.xlsx`,
          [
            { header: t('allocation.column.employee'), value: (r) => r.employee_name },
            { header: isPeriod ? t('allocation.column.totalPctAvg') : t('allocation.column.totalPct'), value: (r) => `${r.total_pct}%` },
            { header: t('common.label.status'), value: (r) => r.is_valid ? t('allocation.status.normal') : t('allocation.status.abnormal') },
            {
              header: t('allocation.column.projectAllocation'),
              value: (r) => r.projects.map((p) => `${p.project_name} ${p.percentage}%${p.role ? ` (${p.role})` : ''}`).join(', '),
            },
          ],
          allocations,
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
            <TextField
              select
              size="small"
              sx={{ width: 130 }}
              label={t('allocation.filter.state')}
              value={stateFilter}
              onChange={(e) => setStateFilter(e.target.value as AllocationState | '')}
            >
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {ALLOCATION_STATES.map((s) => <MenuItem key={s} value={s}>{t(`allocation.filter.stateOption.${s}`)}</MenuItem>)}
            </TextField>
          </>
        }
      >
        <Box sx={{ height: '100%', display: 'flex', flexDirection: 'column', overflow: 'auto' }}>
          <Tabs value={activeTab} onChange={handleTabChange} sx={{ flexShrink: 0, mb: 2 }}>
            <Tab label={t('allocation.tab.overview')} />
            <Tab label={t('allocation.tab.issues')} />
          </Tabs>
          {truncation && (
            <Alert severity="warning" sx={{ mb: 2, flexShrink: 0 }}>
              {t('common.message.dataTruncated', { shown: truncation.shown, total: truncation.total })}
            </Alert>
          )}
          {activeTab === 0 && validationResult && (
            <>
              {validationResult.invalid_count > 0 && (
                <Alert
                  severity="warning"
                  icon={<WarningIcon />}
                  sx={{ mb: 2, flexShrink: 0 }}
                  action={<Button color="inherit" size="small" onClick={() => setActiveTab(1)}>{t('allocation.tab.issues')}</Button>}
                >
                  {t('allocation.alert.anomalies', { count: validationResult.invalid_count })}
                </Alert>
              )}
              <Box sx={{ flexShrink: 0, mb: 2 }}>
                <PageStats
                  items={[
                    { label: t('allocation.stat.totalEmployees'), value: validationResult.total_employees },
                    { label: t('allocation.stat.normalCount'), value: validationResult.valid_count, color: 'green' },
                    { label: t('allocation.stat.abnormalCount'), value: validationResult.invalid_count, color: validationResult.invalid_count > 0 ? 'red' : 'green' },
                  ]}
                />
              </Box>
            </>
          )}
          <Box sx={{ flex: 1, minHeight: 280 }}>
            {activeTab === 0 ? (
              <DataTable
                rows={allocations}
                columns={columns}
                getRowId={(row) => row.employee_id}
                onRowClick={({ row }) => handleViewHistory(row.employee_id, row.employee_name)}
                initialState={{ pagination: { paginationModel: { pageSize: DEFAULT_PAGE_SIZE } } }}
                loading={loading}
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
      </DetailDrawer>

      {/* Join Project Dialog */}
      <Dialog open={joinModalVisible} onClose={() => setJoinModalVisible(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('allocation.dialog.joinProject')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert severity="info">{t('allocation.dialog.employee', { name: selectedEmployee?.name })}</Alert>
            <FormControl fullWidth required>
              <InputLabel>{t('allocation.dialog.project')}</InputLabel>
              <Select
                value={formData.project_id}
                label={t('allocation.dialog.project')}
                onChange={(e) => setFormData({ ...formData, project_id: e.target.value })}
              >
                {projects.map((proj) => (
                  <MenuItem key={proj.id} value={String(proj.id)}>
                    {proj.name} {proj.code ? `(${proj.code})` : ''}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <TextField
              label={t('allocation.dialog.role')}
              value={formData.role}
              onChange={(e) => setFormData({ ...formData, role: e.target.value })}
              fullWidth
            />
            <TextField
              label={t('allocation.dialog.joinDate')}
              required
              type="date"
              value={formData.join_date}
              onChange={(e) => setFormData({ ...formData, join_date: e.target.value })}
              fullWidth
              slotProps={{ inputLabel: { shrink: true } }}
            />
            {joinOverlap.length === 0 ? (
              <Typography variant="body2" color="text.secondary">{t('allocation.dialog.singleProjectHint')}</Typography>
            ) : (
              <ShareEditor rows={joinRows} onChange={handleJoinShareChange} />
            )}
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setJoinModalVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleJoinProject} disabled={joinMutation.isPending || (joinOverlap.length > 0 && !sharesValid(joinRows))}>{t('common.action.confirm')}</Button>
        </DialogActions>
      </Dialog>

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
