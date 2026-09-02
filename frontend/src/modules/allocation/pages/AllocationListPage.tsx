import { useState, useEffect, SyntheticEvent } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Card,
  CardContent,
  Typography,
  Box,
  Button,
  TextField,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  Tabs,
  Tab,
  Chip,
  Alert,
  Grid,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  IconButton,
  Tooltip,
  Drawer,
} from '@mui/material'
import { Add as AddIcon, Refresh as RefreshIcon, Warning as WarningIcon, RemoveCircle as LeaveIcon, History as HistoryIcon, Close as CloseIcon } from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import dayjs from 'dayjs'
import { allocationApi, type MonthlyAllocation, type AllocationValidationResult, type ProjectAssignment } from '../api'
import { employeeApi, type Employee } from '@/modules/employee/api'
import { projectApi, type Project } from '@/modules/project/api'
import { departmentApi, type Department } from '@/modules/organization/api'
import { useToast, DataTable } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

export function AllocationListPage() {
  const { t } = useTranslation()
  const [allocations, setAllocations] = useState<MonthlyAllocation[]>([])
  const [assignments, setAssignments] = useState<ProjectAssignment[]>([])
  const [employees, setEmployees] = useState<Employee[]>([])
  const [projects, setProjects] = useState<Project[]>([])
  const [departments, setDepartments] = useState<Department[]>([])
  const [loading, setLoading] = useState(false)
  const [selectedMonth, setSelectedMonth] = useState(dayjs().format('YYYY-MM'))
  const [filterDepartmentId, setFilterDepartmentId] = useState<string>('')
  const [validationResult, setValidationResult] = useState<AllocationValidationResult | null>(null)
  const [activeTab, setActiveTab] = useState(0)

  // 员工操作相关状态
  const [selectedEmployee, setSelectedEmployee] = useState<{ id: number; name: string } | null>(null)
  const [operationDrawerOpen, setOperationDrawerOpen] = useState(false)
  const [joinModalVisible, setJoinModalVisible] = useState(false)
  const [leaveModalVisible, setLeaveModalVisible] = useState(false)
  const [selectedAssignment, setSelectedAssignment] = useState<ProjectAssignment | null>(null)

  // 历史查看相关状态
  const [historyEmployee, setHistoryEmployee] = useState<{ id: number; name: string } | null>(null)
  const [historyAssignments, setHistoryAssignments] = useState<ProjectAssignment[]>([])
  const [historyLoading, setHistoryLoading] = useState(false)
  const [historyDrawerOpen, setHistoryDrawerOpen] = useState(false)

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


  useEffect(() => {
    loadAllocations()
    loadValidation()
    loadEmployees()
    loadProjects()
    loadDepartments()
  }, [selectedMonth, filterDepartmentId])

  useEffect(() => {
    if (activeTab === 0) {
      loadAssignments()
    }
  }, [activeTab, selectedMonth])

  const loadAllocations = async () => {
    setLoading(true)
    try {
      const res = await allocationApi.getMonthlyAllocations(selectedMonth)
      if (res.success && res.data) {
        let data = res.data
        // Debug: log any allocation > 100%
        data.forEach((item: MonthlyAllocation) => {
          if (item.total_pct > 100) {
            console.warn(`[Allocation] ${item.employee_name} has total_pct=${item.total_pct}%, capping at 100%`)
          }
        })
        // Ensure no allocation exceeds 100%
        data = data.map((item: MonthlyAllocation) => ({
          ...item,
          total_pct: Math.min(item.total_pct, 100),
          is_valid: item.total_pct === 100,
        }))
        if (filterDepartmentId) {
          const deptEmployees = employees.filter(e =>
            e.departments?.some(d => d.department_id === Number(filterDepartmentId))
          )
          const deptEmployeeIds = new Set(deptEmployees.map(e => e.id))
          data = data.filter(a => deptEmployeeIds.has(a.employee_id))
        }
        setAllocations(data)
      }
    } catch {
      toast.error(t('allocation.toast.loadFailed'))
    } finally {
      setLoading(false)
    }
  }

  const loadAssignments = async () => {
    try {
      const res = await allocationApi.listAssignments({ status: 'active', page_size: 100 })
      if (res.success && res.data) {
        setAssignments(res.data.items)
      }
    } catch {
      console.error('Failed to load assignments')
    }
  }

  const loadEmployees = async () => {
    try {
      const res = await employeeApi.list({ status: 'active', page_size: 500 })
      if (res.success && res.data) {
        setEmployees(res.data.items)
      }
    } catch {
      console.error('Failed to load employees')
    }
  }

  const loadProjects = async () => {
    try {
      const res = await projectApi.list({ status: 'active', page_size: 100 })
      if (res.success && res.data) {
        setProjects(res.data.items)
      }
    } catch {
      console.error('Failed to load projects')
    }
  }

  const loadDepartments = async () => {
    try {
      const res = await departmentApi.list({ page_size: 100 })
      if (res.success && res.data) {
        setDepartments(res.data.items)
      }
    } catch {
      console.error('Failed to load departments')
    }
  }

  const loadValidation = async () => {
    try {
      const res = await allocationApi.getAllocationAnomalies(selectedMonth)
      if (res.success && res.data) {
        setValidationResult(res.data)
      }
    } catch {
      console.error('Failed to load validation')
    }
  }

  const handleRecalculate = async () => {
    setLoading(true)
    try {
      const res = await allocationApi.recalculate(selectedMonth)
      if (res.success) {
        toast.success(t('allocation.toast.recalcDone'))
        loadAllocations()
        loadValidation()
      } else {
        toast.error(res.error?.message || t('allocation.toast.recalcFailed'))
      }
    } catch {
      toast.error(t('allocation.toast.recalcFailed'))
    } finally {
      setLoading(false)
    }
  }

  const handleOpenOperationDrawer = (employeeId: number, employeeName: string) => {
    setSelectedEmployee({ id: employeeId, name: employeeName })
    setOperationDrawerOpen(true)
  }

  const handleOpenJoinModal = () => {
    setFormData({ project_id: '', role: '', join_date: dayjs().format('YYYY-MM-DD'), allocation_pct: 100 })
    setJoinModalVisible(true)
  }

  const handleJoinProject = async () => {
    if (!selectedEmployee || !formData.project_id || !formData.join_date) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    try {
      const res = await allocationApi.createAssignment({
        employee_id: selectedEmployee.id,
        project_id: Number(formData.project_id),
        join_date: formData.join_date,
        allocation_pct: formData.allocation_pct,
        role: formData.role || undefined,
      })
      if (res.success) {
        toast.success(t('allocation.toast.joinSuccess'))
        setJoinModalVisible(false)
        setFormData({ project_id: '', role: '', join_date: '', allocation_pct: 100 })
        loadAllocations()
        loadAssignments()
      } else {
        toast.error(res.error?.message || t('allocation.toast.joinFailed'))
      }
    } catch {
      toast.error(t('allocation.toast.joinFailed'))
    }
  }

  const handleOpenLeaveModal = (assignment: ProjectAssignment) => {
    setSelectedAssignment(assignment)
    setLeaveFormData({ leave_date: dayjs().format('YYYY-MM-DD'), reason: '' })
    setLeaveModalVisible(true)
  }

  const handleLeaveProject = async () => {
    if (!selectedAssignment || !leaveFormData.leave_date) {
      toast.error(t('allocation.toast.fillLeaveDate'))
      return
    }
    try {
      const res = await allocationApi.leaveProject(selectedAssignment.id, {
        leave_date: leaveFormData.leave_date,
        reason: leaveFormData.reason || undefined,
      })
      if (res.success) {
        toast.success(t('allocation.toast.leaveSuccess'))
        setLeaveModalVisible(false)
        setSelectedAssignment(null)
        setLeaveFormData({ leave_date: dayjs().format('YYYY-MM-DD'), reason: '' })
        loadAllocations()
        loadAssignments()
      } else {
        toast.error(res.error?.message || t('allocation.toast.leaveFailed'))
      }
    } catch {
      toast.error(t('allocation.toast.leaveFailed'))
    }
  }

  const handleViewHistory = async (employeeId: number, employeeName: string) => {
    setHistoryEmployee({ id: employeeId, name: employeeName })
    setHistoryLoading(true)
    setHistoryDrawerOpen(true)
    try {
      const res = await allocationApi.listAssignments({ employee_id: employeeId, page_size: 100 })
      if (res.success && res.data) {
        setHistoryAssignments(res.data.items)
      }
    } catch {
      toast.error(t('allocation.toast.historyFailed'))
    } finally {
      setHistoryLoading(false)
    }
  }

  const handleTabChange = (_event: SyntheticEvent, newValue: number) => {
    setActiveTab(newValue)
  }

  const getEmployeeAssignments = (employeeId: number) => {
    return assignments.filter(a => a.employee_id === employeeId && a.status === 'active')
  }

  const columns: GridColDef[] = [
    { field: 'employee_name', headerName: t('allocation.column.employee'), width: 150 },
    {
      field: 'total_pct',
      headerName: t('allocation.column.totalPct'),
      width: 100,
      renderCell: (params) => {
        // Ensure total_pct does not exceed 100%
        const displayValue = Math.min(params.value, 100)
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            <Chip
              label={`${displayValue}%`}
              color={displayValue === 100 ? 'success' : displayValue === 0 ? 'default' : 'warning'}
              size="small"
            />
          </Box>
        )
      },
    },
    {
      field: 'is_valid',
      headerName: t('common.label.status'),
      width: 80,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip
            label={params.value ? t('allocation.status.normal') : t('allocation.status.abnormal')}
            color={params.value ? 'success' : 'warning'}
            size="small"
          />
        </Box>
      ),
    },
    {
      field: 'projects',
      headerName: t('allocation.column.projectAllocation'),
      flex: 1,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', height: '100%', gap: 0.5, py: 0.5 }}>
          {params.value.map((p: any, idx: number) => (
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
          <Tooltip title={t('allocation.action.projectOps')}>
            <IconButton
              size="small"
              color="primary"
              onClick={() => handleOpenOperationDrawer(params.row.employee_id, params.row.employee_name)}
            >
              <AddIcon fontSize="small" />
            </IconButton>
          </Tooltip>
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
  ]

  const issueColumns: GridColDef[] = [
    { field: 'employee_name', headerName: t('allocation.column.employee'), width: 150 },
    {
      field: 'total_pct',
      headerName: t('allocation.column.totalPct'),
      width: 100,
      valueGetter: (value) => `${Math.min(value, 100)}%`
    },
    { field: 'issue_type', headerName: t('allocation.column.issueType'), width: 120 },
    { field: 'message', headerName: t('allocation.column.description'), flex: 1 },
  ]

  const currentEmployeeAssignments = selectedEmployee ? getEmployeeAssignments(selectedEmployee.id) : []

  usePageActions(
    <Button variant="outlined" startIcon={<RefreshIcon />} onClick={handleRecalculate} disabled={loading}>{t('allocation.action.recalculate')}</Button>
  )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100%' }}>

      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <CardContent sx={{ flexShrink: 0, pb: 1 }}>
          <Box sx={{ display: 'flex', gap: 2, mb: 1 }}>
            <TextField type="month" size="small" value={selectedMonth} onChange={(e) => setSelectedMonth(e.target.value)} />
            <FormControl size="small" sx={{ minWidth: 150 }}>
              <InputLabel>{t('common.label.department')}</InputLabel>
              <Select value={filterDepartmentId} label={t('common.label.department')} onChange={(e) => setFilterDepartmentId(e.target.value)}>
                <MenuItem value="">{t('common.option.all')}</MenuItem>
                {departments.map((d) => <MenuItem key={d.id} value={String(d.id)}>{d.name}</MenuItem>)}
              </Select>
            </FormControl>
          </Box>
          <Tabs value={activeTab} onChange={handleTabChange}>
            <Tab label={t('allocation.tab.overview')} />
            <Tab label={t('allocation.tab.issues')} />
          </Tabs>
        </CardContent>

      <Box sx={{ flex: 1, overflow: 'hidden', p: 2, pt: 0, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
        {activeTab === 0 && (
          <>
            {validationResult && validationResult.invalid_count > 0 && (
              <Alert
                severity="warning"
                icon={<WarningIcon />}
                sx={{ mb: 2, flexShrink: 0 }}
              >
                <Typography variant="subtitle2">{t('allocation.alert.anomalies', { count: validationResult.invalid_count })}</Typography>
                <Box component="ul" sx={{ m: 0, pl: 2 }}>
                  {validationResult.issues.slice(0, 5).map((issue, idx) => (
                    <Box component="li" key={idx}>
                      {issue.employee_name}: {issue.message}
                    </Box>
                  ))}
                </Box>
              </Alert>
            )}

            {validationResult && (
              <Grid container spacing={2} sx={{ mb: 2, flexShrink: 0 }}>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <Card variant="outlined">
                    <CardContent>
                      <Typography variant="body2" color="text.secondary">{t('allocation.stat.totalEmployees')}</Typography>
                      <Typography variant="h5">{validationResult.total_employees}</Typography>
                    </CardContent>
                  </Card>
                </Grid>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <Card variant="outlined">
                    <CardContent>
                      <Typography variant="body2" color="text.secondary">{t('allocation.stat.normalCount')}</Typography>
                      <Typography variant="h5" color="success.main">{validationResult.valid_count}</Typography>
                    </CardContent>
                  </Card>
                </Grid>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <Card variant="outlined">
                    <CardContent>
                      <Typography variant="body2" color="text.secondary">{t('allocation.stat.abnormalCount')}</Typography>
                      <Typography variant="h5" color={validationResult.invalid_count > 0 ? 'error.main' : 'success.main'}>
                        {validationResult.invalid_count}
                      </Typography>
                    </CardContent>
                  </Card>
                </Grid>
              </Grid>
            )}

            <Box sx={{ flex: 1, minHeight: 0 }}>
              <DataTable
                rows={allocations}
                columns={columns}
                getRowId={(row) => row.employee_id}
                initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
                loading={loading}
              />
            </Box>
          </>
        )}

        {activeTab === 1 && (
          <Box sx={{ flex: 1, minHeight: 0 }}>
            <DataTable
              rows={validationResult?.issues || []}
              columns={issueColumns}
              getRowId={(row: any) => row.employee_id}
              initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
              loading={loading}
            />
          </Box>
        )}
      </Box>
      </Card>

      {/* Operation Drawer */}
      <Drawer open={operationDrawerOpen} onClose={() => setOperationDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 400, p: 2 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Typography variant="h6">{t('allocation.drawer.projectAssignment', { name: selectedEmployee?.name })}</Typography>
            <IconButton onClick={() => setOperationDrawerOpen(false)}>
              <CloseIcon />
            </IconButton>
          </Box>

          <Button variant="contained" startIcon={<AddIcon />} onClick={handleOpenJoinModal} fullWidth sx={{ mb: 2 }}>
            {t('allocation.action.joinProject')}
          </Button>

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
                          {t('allocation.field.allocation', { pct: a.allocation_pct })}
                        </Typography>
                        <Typography variant="caption" color="text.secondary">
                          {t('allocation.field.joinDate', { date: a.join_date })}
                        </Typography>
                      </Box>
                      <Button
                        size="small"
                        color="error"
                        startIcon={<LeaveIcon />}
                        onClick={() => handleOpenLeaveModal(a)}
                      >
                        {t('allocation.action.leave')}
                      </Button>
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
            <TextField
              label={t('allocation.dialog.allocationPct')}
              type="number"
              value={formData.allocation_pct}
              onChange={(e) => setFormData({ ...formData, allocation_pct: Number(e.target.value) })}
              fullWidth
              slotProps={{ htmlInput: { min: 0, max: 100 } }}
              helperText={t('allocation.dialog.allocationHelp')}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setJoinModalVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleJoinProject}>{t('common.action.confirm')}</Button>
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
          <Button variant="contained" color="error" onClick={handleLeaveProject}>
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
                          {t('allocation.field.allocation', { pct: a.allocation_pct })}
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
                        {t('allocation.field.joinDate', { date: a.join_date })}
                      </Typography>
                      {a.leave_date && (
                        <Typography variant="caption" color="text.secondary">
                          {t('allocation.field.leaveDate', { date: a.leave_date })}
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
    </Box>
  )
}
