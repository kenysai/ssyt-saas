import { useState, useEffect, SyntheticEvent } from 'react'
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
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import dayjs from 'dayjs'
import { allocationApi, type MonthlyAllocation, type AllocationValidationResult, type ProjectAssignment } from '../api'
import { employeeApi, type Employee } from '@/modules/employee/api'
import { projectApi, type Project } from '@/modules/project/api'
import { departmentApi, type Department } from '@/modules/organization/api'
import { useToast } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

export function AllocationListPage() {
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
      toast.error('加载分配数据失败')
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
        toast.success('重新计算完成')
        loadAllocations()
        loadValidation()
      } else {
        toast.error(res.error?.message || '计算失败')
      }
    } catch {
      toast.error('重新计算失败')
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
      toast.error('请填写必填字段')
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
        toast.success('加入项目成功')
        setJoinModalVisible(false)
        setFormData({ project_id: '', role: '', join_date: '', allocation_pct: 100 })
        loadAllocations()
        loadAssignments()
      } else {
        toast.error(res.error?.message || '加入失败')
      }
    } catch {
      toast.error('加入失败')
    }
  }

  const handleOpenLeaveModal = (assignment: ProjectAssignment) => {
    setSelectedAssignment(assignment)
    setLeaveFormData({ leave_date: dayjs().format('YYYY-MM-DD'), reason: '' })
    setLeaveModalVisible(true)
  }

  const handleLeaveProject = async () => {
    if (!selectedAssignment || !leaveFormData.leave_date) {
      toast.error('请填写离场日期')
      return
    }
    try {
      const res = await allocationApi.leaveProject(selectedAssignment.id, {
        leave_date: leaveFormData.leave_date,
        reason: leaveFormData.reason || undefined,
      })
      if (res.success) {
        toast.success('撤出项目成功')
        setLeaveModalVisible(false)
        setSelectedAssignment(null)
        setLeaveFormData({ leave_date: dayjs().format('YYYY-MM-DD'), reason: '' })
        loadAllocations()
        loadAssignments()
      } else {
        toast.error(res.error?.message || '撤出失败')
      }
    } catch {
      toast.error('撤出失败')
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
      toast.error('加载历史记录失败')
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
    { field: 'employee_name', headerName: '员工', width: 150 },
    {
      field: 'total_pct',
      headerName: '总分配率',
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
      headerName: '状态',
      width: 80,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip
            label={params.value ? '正常' : '异常'}
            color={params.value ? 'success' : 'warning'}
            size="small"
          />
        </Box>
      ),
    },
    {
      field: 'projects',
      headerName: '项目分配',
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
      headerName: '操作',
      width: 120,
      sortable: false,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Tooltip title="项目操作">
            <IconButton
              size="small"
              color="primary"
              onClick={() => handleOpenOperationDrawer(params.row.employee_id, params.row.employee_name)}
            >
              <AddIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          <Tooltip title="查看历史">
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
    { field: 'employee_name', headerName: '员工', width: 150 },
    {
      field: 'total_pct',
      headerName: '总分配率',
      width: 100,
      valueGetter: (value) => `${Math.min(value, 100)}%`
    },
    { field: 'issue_type', headerName: '问题类型', width: 120 },
    { field: 'message', headerName: '说明', flex: 1 },
  ]

  const currentEmployeeAssignments = selectedEmployee ? getEmployeeAssignments(selectedEmployee.id) : []

  usePageActions(
    <>
      <TextField type="month" size="small" value={selectedMonth} onChange={(e) => setSelectedMonth(e.target.value)} />
      <FormControl size="small" sx={{ minWidth: 150 }}>
        <InputLabel>部门</InputLabel>
        <Select value={filterDepartmentId} label="部门" onChange={(e) => setFilterDepartmentId(e.target.value)}>
          <MenuItem value="">全部</MenuItem>
          {departments.map((d) => <MenuItem key={d.id} value={String(d.id)}>{d.name}</MenuItem>)}
        </Select>
      </FormControl>
      <Button startIcon={<RefreshIcon />} onClick={handleRecalculate} disabled={loading}>重新计算</Button>
    </>
  )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>

      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <CardContent sx={{ flexShrink: 0, pb: 0 }}>
          <Tabs value={activeTab} onChange={handleTabChange}>
            <Tab label="分配概览" />
            <Tab label="异常列表" />
          </Tabs>
        </CardContent>

      <Box sx={{ flex: 1, overflow: 'auto', p: 2, pt: 0, minHeight: 0 }}>
        {activeTab === 0 && (
          <>
            {validationResult && validationResult.invalid_count > 0 && (
              <Alert
                severity="warning"
                icon={<WarningIcon />}
                sx={{ mb: 2 }}
              >
                <Typography variant="subtitle2">发现 {validationResult.invalid_count} 个分配异常</Typography>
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
              <Grid container spacing={2} sx={{ mb: 2 }}>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <Card variant="outlined">
                    <CardContent>
                      <Typography variant="body2" color="text.secondary">总员工数</Typography>
                      <Typography variant="h5">{validationResult.total_employees}</Typography>
                    </CardContent>
                  </Card>
                </Grid>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <Card variant="outlined">
                    <CardContent>
                      <Typography variant="body2" color="text.secondary">正常分配</Typography>
                      <Typography variant="h5" color="success.main">{validationResult.valid_count}</Typography>
                    </CardContent>
                  </Card>
                </Grid>
                <Grid size={{ xs: 12, sm: 4 }}>
                  <Card variant="outlined">
                    <CardContent>
                      <Typography variant="body2" color="text.secondary">异常分配</Typography>
                      <Typography variant="h5" color={validationResult.invalid_count > 0 ? 'error.main' : 'success.main'}>
                        {validationResult.invalid_count}
                      </Typography>
                    </CardContent>
                  </Card>
                </Grid>
              </Grid>
            )}

            <Box sx={{ height: 'calc(100% - 200px)', minHeight: 300 }}>
              <DataGrid
                rows={allocations}
                columns={columns}
                getRowId={(row) => row.employee_id}
                initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
                pageSizeOptions={[20, 50, 100]}
                disableRowSelectionOnClick
                loading={loading}
                sx={{ '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' } }}
              />
            </Box>
          </>
        )}

        {activeTab === 1 && (
          <Box sx={{ height: 'calc(100% - 80px)', minHeight: 300 }}>
            <DataGrid
              rows={validationResult?.issues || []}
              columns={issueColumns}
              getRowId={(row: any) => row.employee_id}
              initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
              pageSizeOptions={[20, 50, 100]}
              disableRowSelectionOnClick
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
            <Typography variant="h6">项目分配 - {selectedEmployee?.name}</Typography>
            <IconButton onClick={() => setOperationDrawerOpen(false)}>
              <CloseIcon />
            </IconButton>
          </Box>

          <Button variant="contained" startIcon={<AddIcon />} onClick={handleOpenJoinModal} fullWidth sx={{ mb: 2 }}>
            加入新项目
          </Button>

          <Typography variant="subtitle2" sx={{ mb: 1 }}>当前项目</Typography>
          {currentEmployeeAssignments.length === 0 ? (
            <Alert severity="info">暂无项目分配</Alert>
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
                          {a.role && `角色：${a.role} | `}
                          分配：{a.allocation_pct}%
                        </Typography>
                        <Typography variant="caption" color="text.secondary">
                          加入：{a.join_date}
                        </Typography>
                      </Box>
                      <Button
                        size="small"
                        color="error"
                        startIcon={<LeaveIcon />}
                        onClick={() => handleOpenLeaveModal(a)}
                      >
                        撤出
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
        <DialogTitle>加入项目</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Alert severity="info">员工：{selectedEmployee?.name}</Alert>
            <FormControl fullWidth required>
              <InputLabel>项目</InputLabel>
              <Select
                value={formData.project_id}
                label="项目"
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
              label="角色"
              value={formData.role}
              onChange={(e) => setFormData({ ...formData, role: e.target.value })}
              fullWidth
            />
            <TextField
              label="加入日期"
              required
              type="date"
              value={formData.join_date}
              onChange={(e) => setFormData({ ...formData, join_date: e.target.value })}
              fullWidth
              slotProps={{ inputLabel: { shrink: true } }}
            />
            <TextField
              label="分配比例 (%)"
              type="number"
              value={formData.allocation_pct}
              onChange={(e) => setFormData({ ...formData, allocation_pct: Number(e.target.value) })}
              fullWidth
              slotProps={{ htmlInput: { min: 0, max: 100 } }}
              helperText="该员工在此项目上的投入比例，多项目时按比例分配"
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setJoinModalVisible(false)}>取消</Button>
          <Button variant="contained" onClick={handleJoinProject}>确定</Button>
        </DialogActions>
      </Dialog>

      {/* Leave Project Dialog */}
      <Dialog open={leaveModalVisible} onClose={() => setLeaveModalVisible(false)} maxWidth="sm" fullWidth>
        <DialogTitle>撤出项目</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            {selectedAssignment && (
              <Alert severity="info">
                员工：<strong>{selectedAssignment.employee?.name}</strong><br />
                项目：<strong>{selectedAssignment.project?.name}</strong><br />
                当前分配：<strong>{selectedAssignment.allocation_pct}%</strong>
              </Alert>
            )}
            <TextField
              label="离场日期"
              required
              type="date"
              value={leaveFormData.leave_date}
              onChange={(e) => setLeaveFormData({ ...leaveFormData, leave_date: e.target.value })}
              fullWidth
              slotProps={{ inputLabel: { shrink: true } }}
            />
            <TextField
              label="离场原因"
              multiline
              rows={2}
              value={leaveFormData.reason}
              onChange={(e) => setLeaveFormData({ ...leaveFormData, reason: e.target.value })}
              fullWidth
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setLeaveModalVisible(false)}>取消</Button>
          <Button variant="contained" color="error" onClick={handleLeaveProject}>
            确认撤出
          </Button>
        </DialogActions>
      </Dialog>

      {/* History Drawer */}
      <Drawer open={historyDrawerOpen} onClose={() => setHistoryDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 450, p: 2 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Typography variant="h6">分配历史 - {historyEmployee?.name}</Typography>
            <IconButton onClick={() => setHistoryDrawerOpen(false)}>
              <CloseIcon />
            </IconButton>
          </Box>

          {historyLoading ? (
            <Typography>加载中...</Typography>
          ) : historyAssignments.length === 0 ? (
            <Alert severity="info">暂无分配记录</Alert>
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
                          {a.role && `角色：${a.role} | `}
                          分配：{a.allocation_pct}%
                        </Typography>
                      </Box>
                      <Chip
                        label={a.status === 'active' ? '进行中' : '已离开'}
                        color={a.status === 'active' ? 'success' : 'default'}
                        size="small"
                      />
                    </Box>
                    <Box sx={{ mt: 1, display: 'flex', gap: 3 }}>
                      <Typography variant="caption" color="text.secondary">
                        加入：{a.join_date}
                      </Typography>
                      {a.leave_date && (
                        <Typography variant="caption" color="text.secondary">
                          离开：{a.leave_date}
                        </Typography>
                      )}
                    </Box>
                    {a.notes && (
                      <Box sx={{ mt: 0.5 }}>
                        <Typography variant="caption" color="text.secondary">
                          备注：{a.notes}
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
