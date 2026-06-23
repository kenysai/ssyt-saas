import { useState, useEffect } from 'react'
import {
  Card,
  CardContent,
  Typography,
  Box,
  Button,
  TextField,
  FormControl,
  InputLabel,
  Select,
  MenuItem,
  IconButton,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  InputAdornment,
  Chip,
  Grid,
  Drawer,
  Menu,
  ListItemIcon,
  ListItemText,
} from '@mui/material'
import {
  Timeline,
  TimelineItem,
  TimelineSeparator,
  TimelineConnector,
  TimelineContent,
  TimelineDot,
} from '@mui/lab'
import {
  Add as AddIcon,
  Delete as DeleteIcon,
  Search as SearchIcon,
  Refresh as RefreshIcon,
  Visibility as VisibilityIcon,
  Edit as EditIcon,
  Check as CheckIcon,
  History as HistoryIcon,
} from '@mui/icons-material'
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import { projectApi, clientApi, type Project, type Client, type ProjectStatusLog } from '../api'
import { useToast, ConfirmDialog } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

const projectStatusColors: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  pending: 'default',
  active: 'primary',
  completed: 'success',
  cancelled: 'error',
  on_hold: 'warning',
}

const projectStatusText: Record<string, string> = {
  pending: '待启动',
  active: '进行中',
  completed: '已完成',
  cancelled: '已取消',
  on_hold: '暂停',
}

// Define valid status transitions
const statusTransitions: Record<string, string[]> = {
  pending: ['active', 'cancelled'],
  active: ['completed', 'on_hold', 'cancelled'],
  on_hold: ['active', 'cancelled'],
  completed: [],
  cancelled: ['pending'],
}

export function ProjectListPage() {
  const [projects, setProjects] = useState<Project[]>([])
  const [clients, setClients] = useState<Client[]>([])
  const [loading, setLoading] = useState(false)
  const [searchName, setSearchName] = useState('')
  const [filterStatus, setFilterStatus] = useState<string>('')
  const [filterClientId, setFilterClientId] = useState<string>('')
  const [createModalVisible, setCreateModalVisible] = useState(false)
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [deleteConfirm, setDeleteConfirm] = useState<Project | null>(null)
  const [detailDrawerOpen, setDetailDrawerOpen] = useState(false)
  const [selectedProject, setSelectedProject] = useState<Project | null>(null)
  const [statusMenuAnchor, setStatusMenuAnchor] = useState<null | HTMLElement>(null)
  const [statusChangeProject, setStatusChangeProject] = useState<Project | null>(null)
  const [statusChangeDialog, setStatusChangeDialog] = useState<{ open: boolean; newStatus: string; reason: string }>({
    open: false,
    newStatus: '',
    reason: '',
  })
  const [statusLogs, setStatusLogs] = useState<ProjectStatusLog[]>([])
  const [formData, setFormData] = useState({
    client_id: '',
    name: '',
    code: '',
    description: '',
    start_date: '',
    end_date: '',
  })
  const toast = useToast()

  useEffect(() => {
    loadProjects()
    loadClients()
  }, [searchName, filterStatus, filterClientId])

  const loadProjects = async () => {
    setLoading(true)
    try {
      const res = await projectApi.list({
        name: searchName || undefined,
        status: filterStatus || undefined,
        client_id: filterClientId ? Number(filterClientId) : undefined,
        page_size: 100,
      })
      if (res.success && res.data) {
        setProjects(res.data.items)
      }
    } catch {
      toast.error('加载项目列表失败')
    } finally {
      setLoading(false)
    }
  }

  const loadClients = async () => {
    try {
      const res = await clientApi.list({ page_size: 100 })
      if (res.success && res.data) {
        setClients(res.data.items)
      }
    } catch {
      console.error('Failed to load clients')
    }
  }

  const handleCreate = async () => {
    if (!formData.client_id || !formData.name) {
      toast.error('请填写必填字段')
      return
    }
    try {
      const res = await projectApi.create({
        client_id: Number(formData.client_id),
        name: formData.name,
        code: formData.code || undefined,
        description: formData.description || undefined,
        start_date: formData.start_date || undefined,
        end_date: formData.end_date || undefined,
      })
      if (res.success) {
        toast.success('项目创建成功')
        setCreateModalVisible(false)
        setFormData({ client_id: '', name: '', code: '', description: '', start_date: '', end_date: '' })
        loadProjects()
      } else {
        toast.error(res.error?.message || '创建失败')
      }
    } catch {
      toast.error('创建项目失败')
    }
  }

  const handleDelete = async (id: number) => {
    try {
      const res = await projectApi.delete(id)
      if (res.success) {
        toast.success('项目删除成功')
        loadProjects()
      } else {
        toast.error(res.error?.message || '删除失败')
      }
    } catch {
      toast.error('删除项目失败')
    }
  }

  const handleViewDetail = async (project: Project) => {
    try {
      const res = await projectApi.get(project.id)
      if (res.success && res.data) {
        setSelectedProject(res.data)
        setDetailDrawerOpen(true)
        loadStatusLogs(project.id)
      }
    } catch {
      toast.error('获取项目详情失败')
    }
  }

  const loadStatusLogs = async (projectId: number) => {
    try {
      const res = await projectApi.getStatusLogs(projectId)
      if (res.success && res.data) {
        setStatusLogs(res.data)
      }
    } catch {
      console.error('Failed to load status logs')
    }
  }

  const handleStatusMenuOpen = (event: React.MouseEvent<HTMLElement>, project: Project) => {
    event.stopPropagation()
    setStatusMenuAnchor(event.currentTarget)
    setStatusChangeProject(project)
  }

  const handleStatusMenuClose = () => {
    setStatusMenuAnchor(null)
    setStatusChangeProject(null)
  }

  const handleStatusChange = (newStatus: string) => {
    setStatusChangeDialog({ open: true, newStatus, reason: '' })
    handleStatusMenuClose()
  }

  const confirmStatusChange = async () => {
    if (!selectedProject) return
    try {
      const res = await projectApi.changeStatus(selectedProject.id, {
        status: statusChangeDialog.newStatus,
        reason: statusChangeDialog.reason || undefined,
      })
      if (res.success) {
        toast.success('状态更新成功')
        setStatusChangeDialog({ open: false, newStatus: '', reason: '' })
        loadProjects()
        if (detailDrawerOpen) {
          handleViewDetail(selectedProject)
        }
      } else {
        toast.error(res.error?.message || '状态更新失败')
      }
    } catch {
      toast.error('状态更新失败')
    }
  }

  const handleEdit = (project: Project) => {
    setSelectedProject(project)
    setFormData({
      client_id: String(project.client_id),
      name: project.name,
      code: project.code || '',
      description: project.description || '',
      start_date: project.start_date || '',
      end_date: project.end_date || '',
    })
    setEditModalVisible(true)
  }

  const handleUpdate = async () => {
    if (!selectedProject || !formData.name) {
      toast.error('请填写必填字段')
      return
    }
    try {
      const res = await projectApi.update(selectedProject.id, {
        name: formData.name,
        code: formData.code || undefined,
        description: formData.description || undefined,
        start_date: formData.start_date || undefined,
        end_date: formData.end_date || undefined,
      })
      if (res.success) {
        toast.success('项目更新成功')
        setEditModalVisible(false)
        setFormData({ client_id: '', name: '', code: '', description: '', start_date: '', end_date: '' })
        loadProjects()
      } else {
        toast.error(res.error?.message || '更新失败')
      }
    } catch {
      toast.error('更新项目失败')
    }
  }

  const columns: GridColDef[] = [
    { field: 'code', headerName: '项目编码', width: 120, valueGetter: (value) => value || '-' },
    { field: 'name', headerName: '项目名称', flex: 1.5, minWidth: 160 },
    {
      field: 'client',
      headerName: '客户',
      width: 120, valueGetter: (_, row) => row.client?.name || '-',
    },
    {
      field: 'status',
      headerName: '状态',
      width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip
            label={projectStatusText[params.value] || params.value}
            color={projectStatusColors[params.value] || 'default'}
            size="small"
          />
        </Box>
      ),
    },
    {
      field: 'owner',
      headerName: '负责人',
      width: 120,
      valueGetter: (_, row) => row.owner?.name || '-',
    },
    { field: 'start_date', headerName: '开始日期', width: 120, valueGetter: (value) => value || '-' },
    { field: 'end_date', headerName: '结束日期', width: 120, valueGetter: (value) => value || '-' },
    {
      field: 'actions',
      headerName: '操作',
      width: 180,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Project
        const allowedTransitions = statusTransitions[row.status] || []
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            <IconButton size="small" onClick={() => handleViewDetail(row)} title="查看详情">
              <VisibilityIcon fontSize="small" />
            </IconButton>
            <IconButton size="small" onClick={() => handleEdit(row)} title="编辑">
              <EditIcon fontSize="small" />
            </IconButton>
            {allowedTransitions.length > 0 && (
              <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, row)} title="更改状态">
                <CheckIcon fontSize="small" />
              </IconButton>
            )}
            <IconButton size="small" color="error" onClick={() => setDeleteConfirm(row)} title="删除">
              <DeleteIcon fontSize="small" />
            </IconButton>
          </Box>
        )
      },
    },
  ]

  usePageActions(
    <>
      <Button startIcon={<RefreshIcon />} onClick={loadProjects}>刷新</Button>
      <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateModalVisible(true)}>新建项目</Button>
    </>
  )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>

      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <CardContent sx={{ flexShrink: 0 }}>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
            <TextField
              placeholder="搜索项目名称"
              size="small"
              value={searchName}
              onChange={(e) => setSearchName(e.target.value)}
              slotProps={{
                input: {
                  startAdornment: (
                    <InputAdornment position="start">
                      <SearchIcon />
                    </InputAdornment>
                  ),
                },
              }}
            />
            <FormControl size="small" sx={{ minWidth: 150 }}>
              <InputLabel>客户</InputLabel>
              <Select value={filterClientId} label="客户" onChange={(e) => setFilterClientId(e.target.value)}>
                <MenuItem value="">全部</MenuItem>
                {clients.map((c) => (
                  <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl size="small" sx={{ minWidth: 120 }}>
              <InputLabel>状态</InputLabel>
              <Select value={filterStatus} label="状态" onChange={(e) => setFilterStatus(e.target.value)}>
                <MenuItem value="">全部</MenuItem>
                {Object.entries(projectStatusText).map(([value, label]) => (
                  <MenuItem key={value} value={value}>{label}</MenuItem>
                ))}
              </Select>
            </FormControl>
          </Box>
        </CardContent>
        <Box sx={{ flex: 1, px: 2, pb: 2, minHeight: 0 }}>
          <DataGrid
            rows={projects}
            columns={columns}
            initialState={{ pagination: { paginationModel: { pageSize: 20 } } }}
            pageSizeOptions={[20, 50, 100]}
            disableRowSelectionOnClick
            loading={loading}
            sx={{ height: '100%', '& .MuiDataGrid-cell': { display: 'flex', alignItems: 'center' } }}
          />
        </Box>
      </Card>

      {/* Create Dialog */}
      <Dialog open={createModalVisible} onClose={() => setCreateModalVisible(false)} maxWidth="md" fullWidth>
        <DialogTitle>新建项目</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <FormControl fullWidth required>
                  <InputLabel>客户</InputLabel>
                  <Select
                    value={formData.client_id}
                    label="客户"
                    onChange={(e) => setFormData({ ...formData, client_id: e.target.value })}
                  >
                    {clients.map((c) => (
                      <MenuItem key={c.id} value={String(c.id)}>
                        {c.name}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="项目名称"
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="项目编码"
                  value={formData.code}
                  onChange={(e) => setFormData({ ...formData, code: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="项目描述"
                  multiline
                  rows={3}
                  value={formData.description}
                  onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="开始日期"
                  type="date"
                  value={formData.start_date}
                  onChange={(e) => setFormData({ ...formData, start_date: e.target.value })}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="结束日期"
                  type="date"
                  value={formData.end_date}
                  onChange={(e) => setFormData({ ...formData, end_date: e.target.value })}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateModalVisible(false)}>取消</Button>
          <Button variant="contained" onClick={handleCreate}>
            创建
          </Button>
        </DialogActions>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title="删除项目"
        message={`确定要删除 "${deleteConfirm?.name}" 吗？`}
        onConfirm={() => deleteConfirm && handleDelete(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText="删除"
      />

      {/* Edit Dialog */}
      <Dialog open={editModalVisible} onClose={() => setEditModalVisible(false)} maxWidth="md" fullWidth>
        <DialogTitle>编辑项目</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="项目名称"
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="项目编码"
                  value={formData.code}
                  onChange={(e) => setFormData({ ...formData, code: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="项目描述"
                  multiline
                  rows={3}
                  value={formData.description}
                  onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="开始日期"
                  type="date"
                  value={formData.start_date}
                  onChange={(e) => setFormData({ ...formData, start_date: e.target.value })}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="结束日期"
                  type="date"
                  value={formData.end_date}
                  onChange={(e) => setFormData({ ...formData, end_date: e.target.value })}
                  fullWidth
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditModalVisible(false)}>取消</Button>
          <Button variant="contained" onClick={handleUpdate}>
            保存
          </Button>
        </DialogActions>
      </Dialog>

      {/* Status Change Menu */}
      <Menu
        anchorEl={statusMenuAnchor}
        open={!!statusMenuAnchor}
        onClose={handleStatusMenuClose}
      >
        {statusChangeProject && statusTransitions[statusChangeProject.status]?.map((newStatus) => (
          <MenuItem key={newStatus} onClick={() => {
            setSelectedProject(statusChangeProject)
            handleStatusChange(newStatus)
          }}>
            <ListItemIcon>
              <CheckIcon fontSize="small" />
            </ListItemIcon>
            <ListItemText>{projectStatusText[newStatus]}</ListItemText>
          </MenuItem>
        ))}
      </Menu>

      {/* Status Change Dialog */}
      <Dialog open={statusChangeDialog.open} onClose={() => setStatusChangeDialog({ open: false, newStatus: '', reason: '' })}>
        <DialogTitle>更改项目状态</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, minWidth: 300 }}>
            <Typography sx={{ mb: 2 }}>
              将状态更改为：<Chip label={projectStatusText[statusChangeDialog.newStatus]} color={projectStatusColors[statusChangeDialog.newStatus]} size="small" sx={{ ml: 1 }} />
            </Typography>
            <TextField
              label="原因说明"
              multiline
              rows={3}
              value={statusChangeDialog.reason}
              onChange={(e) => setStatusChangeDialog({ ...statusChangeDialog, reason: e.target.value })}
              fullWidth
              placeholder="请输入状态变更原因（可选）"
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setStatusChangeDialog({ open: false, newStatus: '', reason: '' })}>取消</Button>
          <Button variant="contained" onClick={confirmStatusChange}>
            确认
          </Button>
        </DialogActions>
      </Dialog>

      {/* Detail Drawer */}
      <Drawer open={detailDrawerOpen} onClose={() => setDetailDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 450, p: 2 }}>
          {selectedProject && (
            <>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
                <Typography variant="h6">项目详情 - {selectedProject.name}</Typography>
                <Box>
                  <IconButton size="small" onClick={() => handleEdit(selectedProject)} title="编辑">
                    <EditIcon fontSize="small" />
                  </IconButton>
                  {statusTransitions[selectedProject.status]?.length > 0 && (
                    <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, selectedProject)} title="更改状态">
                      <CheckIcon fontSize="small" />
                    </IconButton>
                  )}
                </Box>
              </Box>
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography><strong>编码：</strong>{selectedProject.code || '-'}</Typography>
                  <Typography><strong>客户：</strong>{selectedProject.client?.name || '-'}</Typography>
                  <Typography>
                    <strong>状态：</strong>
                    <Chip
                      label={projectStatusText[selectedProject.status] || selectedProject.status}
                      color={projectStatusColors[selectedProject.status] || 'default'}
                      size="small"
                      sx={{ ml: 1 }}
                    />
                  </Typography>
                  <Typography><strong>负责人：</strong>{selectedProject.owner?.name || '-'}</Typography>
                  <Typography><strong>阶段：</strong>{selectedProject.phase || '-'}</Typography>
                  <Typography><strong>开始日期：</strong>{selectedProject.start_date || '-'}</Typography>
                  <Typography><strong>结束日期：</strong>{selectedProject.end_date || '-'}</Typography>
                  <Typography><strong>预计结束：</strong>{selectedProject.estimated_end_date || '-'}</Typography>
                  {selectedProject.contract_amount && (
                    <Typography><strong>合同金额：</strong>{selectedProject.contract_amount}</Typography>
                  )}
                  <Typography><strong>结算方式：</strong>{selectedProject.billing_type || '-'}</Typography>
                  <Typography><strong>结算频率：</strong>{selectedProject.billing_frequency || '-'}</Typography>
                </CardContent>
              </Card>
              {selectedProject.description && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Typography variant="subtitle2">项目描述</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedProject.description}</Typography>
                  </CardContent>
                </Card>
              )}
              {selectedProject.notes && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Typography variant="subtitle2">备注</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedProject.notes}</Typography>
                  </CardContent>
                </Card>
              )}
              {/* Status History Timeline */}
              <Card variant="outlined">
                <CardContent>
                  <Box sx={{ display: 'flex', alignItems: 'center', mb: 2 }}>
                    <HistoryIcon sx={{ mr: 1 }} fontSize="small" />
                    <Typography variant="subtitle2">状态变更历史</Typography>
                  </Box>
                  {statusLogs.length > 0 ? (
                    <Timeline position="left" sx={{ m: 0, p: 0, '& .MuiTimelineItem-root': { minHeight: 40 } }}>
                      {statusLogs.map((log, index) => (
                        <TimelineItem key={log.id}>
                          <TimelineSeparator>
                            <TimelineDot color={index === 0 ? 'primary' : 'grey'} />
                            {index < statusLogs.length - 1 && <TimelineConnector />}
                          </TimelineSeparator>
                          <TimelineContent sx={{ py: 0.5 }}>
                            <Typography variant="body2">
                              <Chip
                                label={log.old_status ? (projectStatusText[log.old_status] || log.old_status) : '初始'}
                                size="small"
                                sx={{ mr: 0.5 }}
                              />
                              →
                              <Chip
                                label={projectStatusText[log.new_status] || log.new_status}
                                size="small"
                                color={projectStatusColors[log.new_status] || 'default'}
                                sx={{ ml: 0.5 }}
                              />
                            </Typography>
                            {log.reason && (
                              <Box sx={{ display: 'block' }}>
                                <Typography variant="caption" color="text.secondary">
                                  原因：{log.reason}
                                </Typography>
                              </Box>
                            )}
                            <Box sx={{ display: 'block' }}>
                              <Typography variant="caption" color="text.secondary">
                                {log.changed_at} {log.changed_by && `by ${log.changed_by}`}
                              </Typography>
                            </Box>
                          </TimelineContent>
                        </TimelineItem>
                      ))}
                    </Timeline>
                  ) : (
                    <Typography variant="body2" color="text.secondary">
                      暂无状态变更记录
                    </Typography>
                  )}
                </CardContent>
              </Card>
            </>
          )}
        </Box>
      </Drawer>
    </Box>
  )
}
