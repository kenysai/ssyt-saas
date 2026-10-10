import { useState, useMemo, useCallback, useEffect, SyntheticEvent } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Card,
  CardContent,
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
  Drawer,
} from '@mui/material'
import { Add as AddIcon, Calculate as CalculateIcon, Refresh as RefreshIcon, Warning as WarningIcon, RemoveCircle as LeaveIcon, History as HistoryIcon, Close as CloseIcon, Search as SearchIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import { dateOnly, formatDate } from '@/utils/date'
import { allocationApi, type MonthlyAllocation, type ProjectAssignment, type CreateAssignmentRequest, type LeaveProjectRequest, type AllocationValidationResult, type RebalanceRequest } from '../api'
import { ShareEditor } from '../components/ShareEditor'
import { evenSplit, sharesValid, type ShareRow } from '../components/shares'
import { employeeApi } from '@/modules/employee/api'
import { projectApi } from '@/modules/project/api'
import { departmentApi, type Department } from '@/modules/organization/api'
import { useToast, DataTable, ListPageShell, PageStats, DepartmentCascader, MonthRangePicker, type MonthRange } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { apiErrorMessage } from '@/utils/password'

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
  const [activeTab, setActiveTab] = useState(0)

  // 员工操作相关状态
  const [selectedEmployee, setSelectedEmployee] = useState<{ id: number; name: string } | null>(null)
  const [operationDrawerOpen, setOperationDrawerOpen] = useState(false)
  const [joinModalVisible, setJoinModalVisible] = useState(false)
  const [leaveModalVisible, setLeaveModalVisible] = useState(false)
  const [selectedAssignment, setSelectedAssignment] = useState<ProjectAssignment | null>(null)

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
  const [leaveFormData, setLeaveFormData] = useState({
    leave_date: dayjs().format('YYYY-MM-DD'),
    reason: '',
  })
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEditAllocation = useAuthStore(s => s.hasPermission)('allocation:edit')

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
  const assignments = assignmentsData?.success ? assignmentsData.data.items : []

  const { data: employeesData } = useQuery({
    queryKey: ['employees', 'active-all'],
    queryFn: () => employeeApi.list({ status: 'active', page_size: FULL_PAGE_SIZE }),
  })

  const { data: projectsData } = useQuery({
    queryKey: ['projects', 'active-all'],
    queryFn: () => projectApi.list({ status: 'active', page_size: FULL_PAGE_SIZE }),
  })
  const projects = projectsData?.success ? projectsData.data.items : []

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

  const allocations = useMemo(() => {
    const keyword = searchName.trim().toLowerCase()
    const data = (monthlyData ?? []).filter(a => !keyword || a.employee_name.toLowerCase().includes(keyword))
    if (!filterDepartmentId) return data
    // A parent department matches everyone in its sub-departments too.
    const scopeIds = collectDepartmentIds(departments, Number(filterDepartmentId))
    const employees = employeesData?.success ? employeesData.data.items : []
    const deptEmployeeIds = new Set(
      employees
        .filter(e => e.departments?.some(d => scopeIds.has(d.department_id)))
        .map(e => e.id)
    )
    return data.filter(a => deptEmployeeIds.has(a.employee_id))
  }, [monthlyData, employeesData, departments, filterDepartmentId, searchName])

  // Lookups loaded with FULL_PAGE_SIZE: warn if the backend cap cut them short.
  const truncation = [employeesData, assignmentsData, projectsData]
    .map(d => (d?.success ? { shown: d.data.items.length, total: d.data.total } : null))
    .find(c => c && c.total > c.shown)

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
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.toast.joinFailed'))),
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

  const handleOpenLeaveModal = (assignment: ProjectAssignment) => {
    setSelectedAssignment(assignment)
    setLeaveFormData({ leave_date: dayjs().format('YYYY-MM-DD'), reason: '' })
    setLeaveModalVisible(true)
  }

  const leaveMutation = useMutation({
    mutationFn: ({ id, data }: { id: number; data: LeaveProjectRequest }) => allocationApi.leaveProject(id, data),
    onSuccess: () => {
      toast.success(t('allocation.toast.leaveSuccess'))
      setLeaveModalVisible(false)
      setSelectedAssignment(null)
      setLeaveFormData({ leave_date: dayjs().format('YYYY-MM-DD'), reason: '' })
      invalidateAllocations()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.toast.leaveFailed'))),
  })

  const handleLeaveProject = () => {
    if (!selectedAssignment || !leaveFormData.leave_date) {
      toast.error(t('allocation.toast.fillLeaveDate'))
      return
    }
    leaveMutation.mutate({
      id: selectedAssignment.id,
      data: {
        leave_date: leaveFormData.leave_date,
        reason: leaveFormData.reason || undefined,
      },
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
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 120,
      sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          {canEditAllocation && (
            <Tooltip title={t('allocation.action.projectOps')}>
              <IconButton
                size="small"
                color="primary"
                onClick={() => handleOpenOperationDrawer(params.row.employee_id, params.row.employee_name)}
              >
                <AddIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
          <Tooltip title={t('allocation.action.viewHistory')}>
            <IconButton
              size="small"
              onClick={() => handleViewHistory(params.row.employee_id, params.row.employee_name)}
            >
              <HistoryIcon fontSize="small" />
            </IconButton>
          </Tooltip>
        </Box>
      ),
    },
  ], [t, isPeriod, canEditAllocation, handleOpenOperationDrawer, handleViewHistory])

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

  return (
    <>
      <ListPageShell
        actions={
          <>
            <Button startIcon={<RefreshIcon />} onClick={invalidateAllocations}>{t('common.action.refresh')}</Button>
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
              slotProps={{ input: { startAdornment: (<InputAdornment position="start"><SearchIcon /></InputAdornment>) } }}
            />
            <MonthRangePicker label={t('common.monthRange.label')} minWidth={190} value={range} onChange={setRange} />
            <DepartmentCascader
              multiple={false}
              size="small"
              minWidth={150}
              departments={departments}
              label={t('common.label.department')}
              value={filterDepartmentId ? Number(filterDepartmentId) : null}
              onChange={(id) => setFilterDepartmentId(id == null ? '' : String(id))}
            />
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
                initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
                loading={loading}
              />
            ) : (
              <DataTable
                rows={validationResult?.issues || []}
                columns={issueColumns}
                getRowId={(row: AllocationValidationResult['issues'][number]) => row.employee_id}
                initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
                loading={loading}
              />
            )}
          </Box>
        </Box>
      </ListPageShell>

      {/* Operation Drawer */}
      <Drawer open={operationDrawerOpen} onClose={() => setOperationDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 400, p: 2 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Typography variant="h6">{t('allocation.drawer.projectAssignment', { name: selectedEmployee?.name })}</Typography>
            <IconButton onClick={() => setOperationDrawerOpen(false)}>
              <CloseIcon />
            </IconButton>
          </Box>

          {canEditAllocation && (
            <Button variant="contained" startIcon={<AddIcon />} onClick={handleOpenJoinModal} fullWidth sx={{ mb: 2 }}>
              {t('allocation.action.joinProject')}
            </Button>
          )}

          {canEditAllocation && rebalanceTargets.length >= 2 && (
            <Button
              variant="outlined"
              onClick={() => { setRebalanceShares(null); setRebalanceVisible(true) }}
              fullWidth
              sx={{ mb: 2 }}
            >
              {t('allocation.action.rebalance')}
            </Button>
          )}

          <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('allocation.drawer.currentProjects')}</Typography>
          {currentEmployeeAssignments.length === 0 ? (
            <Alert severity="info">{t('allocation.drawer.noProjects')}</Alert>
          ) : (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
              {currentEmployeeAssignments.map((a) => (
                <Card key={a.id} variant="outlined">
                  <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                    <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
                      <Box sx={{ flex: 1 }}>
                        <Typography variant="subtitle2">
                          {a.project?.name} {a.project?.code && `(${a.project?.code})`}
                        </Typography>
                        <Typography variant="body2" color="text.secondary">
                          {a.role && `${t('allocation.field.role', { role: a.role })} | `}
                          {isSingleProject ? t('allocation.field.allocationSingle') : t('allocation.field.allocation', { pct: a.allocation_pct })}
                        </Typography>
                        <Typography variant="caption" color="text.secondary">
                          {t('allocation.field.joinDate', { date: formatDate(a.join_date) })}
                        </Typography>
                      </Box>
                      {canEditAllocation && (
                        <Button
                          size="small"
                          color="error"
                          startIcon={<LeaveIcon />}
                          onClick={() => handleOpenLeaveModal(a)}
                        >
                          {t('allocation.action.leave')}
                        </Button>
                      )}
                    </Box>
                  </CardContent>
                </Card>
              ))}
            </Box>
          )}
        </Box>
      </Drawer>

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

      {/* Leave Project Dialog */}
      <Dialog open={leaveModalVisible} onClose={() => setLeaveModalVisible(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('allocation.dialog.leaveProject')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            {selectedAssignment && (
              <Alert severity="info">
                {t('allocation.dialog.employee', { name: selectedAssignment.employee?.name })}<br />
                {t('allocation.dialog.project')}：<strong>{selectedAssignment.project?.name}</strong><br />
                {t('allocation.dialog.currentAllocation', { pct: selectedAssignment.allocation_pct })}
              </Alert>
            )}
            <TextField
              label={t('allocation.dialog.leaveDate')}
              required
              type="date"
              value={leaveFormData.leave_date}
              onChange={(e) => setLeaveFormData({ ...leaveFormData, leave_date: e.target.value })}
              fullWidth
              slotProps={{ inputLabel: { shrink: true } }}
            />
            <TextField
              label={t('allocation.dialog.leaveReason')}
              multiline
              rows={2}
              value={leaveFormData.reason}
              onChange={(e) => setLeaveFormData({ ...leaveFormData, reason: e.target.value })}
              fullWidth
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setLeaveModalVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" color="error" onClick={handleLeaveProject} disabled={leaveMutation.isPending}>
            {t('allocation.dialog.confirmLeave')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* History Drawer */}
      <Drawer open={historyDrawerOpen} onClose={() => setHistoryDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 450, p: 2 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Typography variant="h6">{t('allocation.drawer.historyTitle', { name: historyEmployee?.name })}</Typography>
            <IconButton onClick={() => setHistoryDrawerOpen(false)}>
              <CloseIcon />
            </IconButton>
          </Box>

          {historyLoading ? (
            <Typography>{t('common.message.loading')}</Typography>
          ) : historyAssignments.length === 0 ? (
            <Alert severity="info">{t('allocation.history.noRecords')}</Alert>
          ) : (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
              {historyAssignments.map((a) => (
                <Card key={a.id} variant="outlined">
                  <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                    <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                      <Box>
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
                      <Box sx={{ mt: 0.5 }}>
                        <Typography variant="caption" color="text.secondary">
                          {t('allocation.field.notes', { notes: a.notes })}
                        </Typography>
                      </Box>
                    )}
                  </CardContent>
                </Card>
              ))}
            </Box>
          )}
        </Box>
      </Drawer>
    </>
  )
}
