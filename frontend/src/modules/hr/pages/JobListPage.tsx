import { useState, useEffect } from 'react'
import {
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
  Card,
  CardContent,
  Menu,
  ListItemIcon,
  ListItemText,
} from '@mui/material'
import { Add as AddIcon, Delete as DeleteIcon, Search as SearchIcon, Refresh as RefreshIcon, Visibility as VisibilityIcon, MoreVert as MoreVertIcon, PlayArrow as PlayArrowIcon, Pause as PauseIcon, Stop as StopIcon, CheckCircle as CheckCircleIcon, Replay as ReplayIcon, Edit as EditIcon } from '@mui/icons-material'
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import { jobApi, type Job } from '../api'
import { departmentApi } from '@/modules/organization/api'
import type { Department } from '@/modules/organization/api'
import { useToast, ConfirmDialog } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

const jobStatusText: Record<string, string> = {
  draft: '草稿',
  open: '招聘中',
  closed: '已关闭',
  on_hold: '暂停',
  filled: '已招满',
}

const jobStatusColors: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  draft: 'default',
  open: 'primary',
  closed: 'default',
  on_hold: 'warning',
  filled: 'success',
}

const employmentTypeText: Record<string, string> = {
  full_time: '全职',
  part_time: '兼职',
  contract: '合同制',
  internship: '实习',
}

// Valid status transitions for jobs
const validJobTransitions: Record<string, { value: string; label: string; icon: string }[]> = {
  draft: [
    { value: 'open', label: '发布招聘', icon: 'play' },
  ],
  open: [
    { value: 'on_hold', label: '暂停招聘', icon: 'pause' },
    { value: 'closed', label: '关闭职位', icon: 'stop' },
    { value: 'filled', label: '标记招满', icon: 'check' },
  ],
  on_hold: [
    { value: 'open', label: '恢复招聘', icon: 'play' },
    { value: 'closed', label: '关闭职位', icon: 'stop' },
  ],
  closed: [
    { value: 'open', label: '重新开放', icon: 'replay' },
  ],
  filled: [
    { value: 'open', label: '重新开放', icon: 'replay' },
  ],
}

export function JobListPage() {
  const [jobs, setJobs] = useState<Job[]>([])
  const [loading, setLoading] = useState(false)
  const [searchTitle, setSearchTitle] = useState('')
  const [filterStatus, setFilterStatus] = useState<string>('')
  const [filterDepartment, setFilterDepartment] = useState<string>('')
  const [createModalVisible, setCreateModalVisible] = useState(false)
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [deleteConfirm, setDeleteConfirm] = useState<Job | null>(null)
  const [detailDrawerOpen, setDetailDrawerOpen] = useState(false)
  const [selectedJob, setSelectedJob] = useState<Job | null>(null)
  const [statusMenuAnchor, setStatusMenuAnchor] = useState<null | HTMLElement>(null)
  const [statusMenuJob, setStatusMenuJob] = useState<Job | null>(null)
  const [formData, setFormData] = useState({
    title: '',
    code: '',
    department_id: '',
    location: '',
    employment_type: '',
    headcount: 1,
    min_salary: '',
    max_salary: '',
    currency: 'CNY',
    min_experience: '',
    max_experience: '',
    min_education: '',
    responsibilities: '',
    requirements: '',
    benefits: '',
  })
  const [departments, setDepartments] = useState<Department[]>([])
  const toast = useToast()

  useEffect(() => {
    loadJobs()
  }, [searchTitle, filterStatus, filterDepartment])

  useEffect(() => {
    loadDepartments()
  }, [])

  const loadJobs = async () => {
    setLoading(true)
    try {
      const res = await jobApi.list({
        title: searchTitle || undefined,
        status: filterStatus || undefined,
        department_id: filterDepartment ? Number(filterDepartment) : undefined,
        page_size: 100,
      })
      if (res.success && res.data) {
        setJobs(res.data.items)
      }
    } catch {
      toast.error('加载职位列表失败')
    } finally {
      setLoading(false)
    }
  }

  const loadDepartments = async () => {
    try {
      const res = await departmentApi.tree()
      if (res.success && res.data) {
        // Flatten tree for select options
        const flattenDepartments = (deps: Department[], result: Department[] = []): Department[] => {
          for (const dep of deps) {
            result.push(dep)
            if (dep.children?.length) {
              flattenDepartments(dep.children, result)
            }
          }
          return result
        }
        setDepartments(flattenDepartments(res.data.departments))
      }
    } catch {
      // Ignore department load error
    }
  }

  const handleCreate = async () => {
    if (!formData.title || !formData.employment_type) {
      toast.error('请填写必填字段')
      return
    }
    try {
      const res = await jobApi.create({
        title: formData.title,
        code: formData.code || undefined,
        department_id: formData.department_id ? Number(formData.department_id) : undefined,
        location: formData.location || undefined,
        employment_type: formData.employment_type,
        headcount: formData.headcount,
        min_salary: formData.min_salary ? Number(formData.min_salary) : undefined,
        max_salary: formData.max_salary ? Number(formData.max_salary) : undefined,
        currency: formData.currency,
        min_experience: formData.min_experience ? Number(formData.min_experience) : undefined,
        max_experience: formData.max_experience ? Number(formData.max_experience) : undefined,
        min_education: formData.min_education || undefined,
        responsibilities: formData.responsibilities || undefined,
        requirements: formData.requirements || undefined,
        benefits: formData.benefits || undefined,
      })
      if (res.success) {
        toast.success('职位创建成功')
        setCreateModalVisible(false)
        resetForm()
        loadJobs()
      } else {
        toast.error(res.error?.message || '创建失败')
      }
    } catch {
      toast.error('创建职位失败')
    }
  }

  const handleUpdateStatus = async (id: number, status: string) => {
    try {
      const res = await jobApi.updateStatus(id, status)
      if (res.success) {
        toast.success('状态更新成功')
        loadJobs()
        if (selectedJob?.id === id) {
          const updated = await jobApi.get(id)
          if (updated.success && updated.data) {
            setSelectedJob(updated.data)
          }
        }
      } else {
        toast.error(res.error?.message || '更新失败')
      }
    } catch {
      toast.error('更新状态失败')
    }
  }

  const handleStatusMenuOpen = (event: React.MouseEvent<HTMLElement>, job: Job) => {
    setStatusMenuAnchor(event.currentTarget)
    setStatusMenuJob(job)
  }

  const handleStatusMenuClose = () => {
    setStatusMenuAnchor(null)
    setStatusMenuJob(null)
  }

  const handleQuickStatusChange = async (status: string) => {
    if (!statusMenuJob) return
    await handleUpdateStatus(statusMenuJob.id, status)
    handleStatusMenuClose()
  }

  const handleDelete = async (id: number) => {
    try {
      const res = await jobApi.delete(id)
      if (res.success) {
        toast.success('职位删除成功')
        loadJobs()
      } else {
        toast.error(res.error?.message || '删除失败')
      }
    } catch {
      toast.error('删除职位失败')
    }
  }

  const handleEdit = async () => {
    if (!selectedJob || !formData.title || !formData.employment_type) {
      toast.error('请填写必填字段')
      return
    }
    try {
      const res = await jobApi.update(selectedJob.id, {
        title: formData.title,
        code: formData.code || undefined,
        department_id: formData.department_id ? Number(formData.department_id) : undefined,
        location: formData.location || undefined,
        employment_type: formData.employment_type,
        headcount: formData.headcount,
        min_salary: formData.min_salary ? Number(formData.min_salary) : undefined,
        max_salary: formData.max_salary ? Number(formData.max_salary) : undefined,
        currency: formData.currency,
        min_experience: formData.min_experience ? Number(formData.min_experience) : undefined,
        max_experience: formData.max_experience ? Number(formData.max_experience) : undefined,
        min_education: formData.min_education || undefined,
        responsibilities: formData.responsibilities || undefined,
        requirements: formData.requirements || undefined,
        benefits: formData.benefits || undefined,
      })
      if (res.success) {
        toast.success('职位更新成功')
        setEditModalVisible(false)
        loadJobs()
        // Refresh selected job
        const updated = await jobApi.get(selectedJob.id)
        if (updated.success && updated.data) {
          setSelectedJob(updated.data)
        }
      } else {
        toast.error(res.error?.message || '更新失败')
      }
    } catch {
      toast.error('更新职位失败')
    }
  }

  const handleOpenEdit = (job: Job) => {
    setSelectedJob(job)
    setFormData({
      title: job.title,
      code: job.code || '',
      department_id: job.department_id ? String(job.department_id) : '',
      location: job.location || '',
      employment_type: job.employment_type,
      headcount: job.headcount,
      min_salary: job.min_salary ? String(job.min_salary) : '',
      max_salary: job.max_salary ? String(job.max_salary) : '',
      currency: job.currency || 'CNY',
      min_experience: job.min_experience ? String(job.min_experience) : '',
      max_experience: job.max_experience ? String(job.max_experience) : '',
      min_education: job.min_education || '',
      responsibilities: job.responsibilities || '',
      requirements: job.requirements || '',
      benefits: job.benefits || '',
    })
    setEditModalVisible(true)
  }

  const resetForm = () => {
    setFormData({
      title: '',
      code: '',
      department_id: '',
      location: '',
      employment_type: '',
      headcount: 1,
      min_salary: '',
      max_salary: '',
      currency: 'CNY',
      min_experience: '',
      max_experience: '',
      min_education: '',
      responsibilities: '',
      requirements: '',
      benefits: '',
    })
  }

  const handleViewDetail = async (job: Job) => {
    try {
      const res = await jobApi.get(job.id)
      if (res.success && res.data) {
        setSelectedJob(res.data)
        setDetailDrawerOpen(true)
      }
    } catch {
      toast.error('获取职位详情失败')
    }
  }

  const columns: GridColDef[] = [
    { field: 'code', headerName: '编码', width: 100, valueGetter: (value) => value || '-' },
    { field: 'title', headerName: '职位名称', flex: 1.5, minWidth: 160 },
    {
      field: 'department',
      headerName: '部门',
      flex: 1,
      minWidth: 100,
      valueGetter: (_, row) => row.department?.name || '-',
    },
    { field: 'location', headerName: '地点', width: 100, valueGetter: (value) => value || '-' },
    {
      field: 'employment_type',
      headerName: '类型',
      width: 80,
      valueGetter: (value) => employmentTypeText[value] || value,
    },
    {
      field: 'status',
      headerName: '状态',
      width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip label={jobStatusText[params.value] || params.value} color={jobStatusColors[params.value] || 'default'} size="small" />
        </Box>
      ),
    },
    {
      field: 'headcount',
      headerName: '招聘人数',
      width: 100,
      valueGetter: (_, row) => `${row.filled_count}/${row.headcount}`,
    },
    {
      field: 'salary',
      headerName: '薪资范围',
      width: 150,
      valueGetter: (_, row) => {
        if (!row.min_salary && !row.max_salary) return '-'
        const currency = row.currency || 'CNY'
        if (row.min_salary && row.max_salary) return `${row.min_salary}-${row.max_salary}${currency}`
        return `${row.min_salary || row.max_salary}${currency}`
      },
    },
    {
      field: 'actions',
      headerName: '操作',
      width: 250,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Job
        const transitions = validJobTransitions[row.status] || []
        const canEdit = row.status === 'closed' || row.status === 'draft'
        return (
          <Box sx={{ display: 'flex', gap: 0.5, alignItems: 'center', height: '100%' }}>
            <IconButton size="small" onClick={() => handleViewDetail(row)} title="查看详情">
              <VisibilityIcon fontSize="small" />
            </IconButton>
            {canEdit && (
              <IconButton size="small" onClick={() => handleOpenEdit(row)} title="编辑">
                <EditIcon fontSize="small" />
              </IconButton>
            )}
            {transitions.length > 0 && (
              <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, row)} title="状态操作">
                <MoreVertIcon fontSize="small" />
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
      <Button startIcon={<RefreshIcon />} onClick={loadJobs}>刷新</Button>
      <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateModalVisible(true)}>新建职位</Button>
    </>
  )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>

      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <CardContent sx={{ flexShrink: 0 }}>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
            <TextField
              placeholder="搜索职位名称"
              size="small"
              value={searchTitle}
              onChange={(e) => setSearchTitle(e.target.value)}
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
            <FormControl size="small" sx={{ minWidth: 120 }}>
              <InputLabel>状态</InputLabel>
              <Select value={filterStatus} label="状态" onChange={(e) => setFilterStatus(e.target.value)}>
                <MenuItem value="">全部</MenuItem>
                {Object.entries(jobStatusText).map(([value, label]) => (
                  <MenuItem key={value} value={value}>{label}</MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl size="small" sx={{ minWidth: 150 }}>
              <InputLabel>部门</InputLabel>
              <Select value={filterDepartment} label="部门" onChange={(e) => setFilterDepartment(e.target.value)}>
                <MenuItem value="">全部</MenuItem>
                {departments.map((dep) => (
                  <MenuItem key={dep.id} value={dep.id}>{dep.name}</MenuItem>
                ))}
              </Select>
            </FormControl>
          </Box>
        </CardContent>

        <Box sx={{ flex: 1, px: 2, pb: 2, minHeight: 0 }}>
          <DataGrid
            rows={jobs}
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
        <DialogTitle>新建职位</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="职位名称"
                  required
                  value={formData.title}
                  onChange={(e) => setFormData({ ...formData, title: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="职位编码"
                  value={formData.code}
                  onChange={(e) => setFormData({ ...formData, code: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>所属部门</InputLabel>
                  <Select
                    value={formData.department_id}
                    label="所属部门"
                    onChange={(e) => setFormData({ ...formData, department_id: e.target.value })}
                  >
                    <MenuItem value="">无</MenuItem>
                    {departments.map((dep) => (
                      <MenuItem key={dep.id} value={dep.id}>{dep.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="工作地点"
                  value={formData.location}
                  onChange={(e) => setFormData({ ...formData, location: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth required>
                  <InputLabel>用工类型</InputLabel>
                  <Select
                    value={formData.employment_type}
                    label="用工类型"
                    onChange={(e) => setFormData({ ...formData, employment_type: e.target.value })}
                  >
                    {Object.entries(employmentTypeText).map(([value, label]) => (
                      <MenuItem key={value} value={value}>{label}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="招聘人数"
                  type="number"
                  value={formData.headcount}
                  onChange={(e) => setFormData({ ...formData, headcount: Number(e.target.value) })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>学历要求</InputLabel>
                  <Select
                    value={formData.min_education}
                    label="学历要求"
                    onChange={(e) => setFormData({ ...formData, min_education: e.target.value })}
                  >
                    <MenuItem value="">无</MenuItem>
                    <MenuItem value="high_school">高中</MenuItem>
                    <MenuItem value="bachelor">本科</MenuItem>
                    <MenuItem value="master">硕士</MenuItem>
                    <MenuItem value="doctor">博士</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="岗位职责"
                  multiline
                  rows={4}
                  value={formData.responsibilities}
                  onChange={(e) => setFormData({ ...formData, responsibilities: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="任职要求"
                  multiline
                  rows={4}
                  value={formData.requirements}
                  onChange={(e) => setFormData({ ...formData, requirements: e.target.value })}
                  fullWidth
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateModalVisible(false)}>取消</Button>
          <Button variant="contained" onClick={handleCreate}>创建</Button>
        </DialogActions>
      </Dialog>

      {/* Edit Dialog */}
      <Dialog open={editModalVisible} onClose={() => setEditModalVisible(false)} maxWidth="md" fullWidth>
        <DialogTitle>编辑职位</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="职位名称"
                  required
                  value={formData.title}
                  onChange={(e) => setFormData({ ...formData, title: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="职位编码"
                  value={formData.code}
                  onChange={(e) => setFormData({ ...formData, code: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>所属部门</InputLabel>
                  <Select
                    value={formData.department_id}
                    label="所属部门"
                    onChange={(e) => setFormData({ ...formData, department_id: e.target.value })}
                  >
                    <MenuItem value="">无</MenuItem>
                    {departments.map((dep) => (
                      <MenuItem key={dep.id} value={dep.id}>{dep.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="工作地点"
                  value={formData.location}
                  onChange={(e) => setFormData({ ...formData, location: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth required>
                  <InputLabel>用工类型</InputLabel>
                  <Select
                    value={formData.employment_type}
                    label="用工类型"
                    onChange={(e) => setFormData({ ...formData, employment_type: e.target.value })}
                  >
                    {Object.entries(employmentTypeText).map(([value, label]) => (
                      <MenuItem key={value} value={value}>{label}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="招聘人数"
                  type="number"
                  value={formData.headcount}
                  onChange={(e) => setFormData({ ...formData, headcount: Number(e.target.value) })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="最低薪资"
                  type="number"
                  value={formData.min_salary}
                  onChange={(e) => setFormData({ ...formData, min_salary: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="最高薪资"
                  type="number"
                  value={formData.max_salary}
                  onChange={(e) => setFormData({ ...formData, max_salary: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="最低经验(年)"
                  type="number"
                  value={formData.min_experience}
                  onChange={(e) => setFormData({ ...formData, min_experience: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="最高经验(年)"
                  type="number"
                  value={formData.max_experience}
                  onChange={(e) => setFormData({ ...formData, max_experience: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>学历要求</InputLabel>
                  <Select
                    value={formData.min_education}
                    label="学历要求"
                    onChange={(e) => setFormData({ ...formData, min_education: e.target.value })}
                  >
                    <MenuItem value="">无</MenuItem>
                    <MenuItem value="high_school">高中</MenuItem>
                    <MenuItem value="bachelor">本科</MenuItem>
                    <MenuItem value="master">硕士</MenuItem>
                    <MenuItem value="doctor">博士</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="岗位职责"
                  multiline
                  rows={4}
                  value={formData.responsibilities}
                  onChange={(e) => setFormData({ ...formData, responsibilities: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="任职要求"
                  multiline
                  rows={4}
                  value={formData.requirements}
                  onChange={(e) => setFormData({ ...formData, requirements: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="福利待遇"
                  multiline
                  rows={3}
                  value={formData.benefits}
                  onChange={(e) => setFormData({ ...formData, benefits: e.target.value })}
                  fullWidth
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditModalVisible(false)}>取消</Button>
          <Button variant="contained" onClick={handleEdit}>保存</Button>
        </DialogActions>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title="删除职位"
        message={`确定要删除 "${deleteConfirm?.title}" 吗？`}
        onConfirm={() => deleteConfirm && handleDelete(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText="删除"
      />

      {/* Detail Drawer */}
      <Drawer open={detailDrawerOpen} onClose={() => setDetailDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 400, p: 2 }}>
          {selectedJob && (
            <>
              <Typography variant="h6" sx={{ mb: 2 }}>
                职位详情 - {selectedJob.title}
              </Typography>
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography><strong>编码：</strong>{selectedJob.code || '-'}</Typography>
                  <Typography><strong>部门：</strong>{selectedJob.department?.name || '-'}</Typography>
                  <Typography><strong>地点：</strong>{selectedJob.location || '-'}</Typography>
                  <Typography><strong>类型：</strong>{employmentTypeText[selectedJob.employment_type] || selectedJob.employment_type}</Typography>
                  <Typography><strong>状态：</strong>{jobStatusText[selectedJob.status] || selectedJob.status}</Typography>
                  <Typography><strong>招聘人数：</strong>{selectedJob.filled_count}/{selectedJob.headcount}</Typography>
                  <Typography><strong>薪资范围：</strong>{
                    selectedJob.min_salary && selectedJob.max_salary
                      ? `${selectedJob.min_salary}-${selectedJob.max_salary} ${selectedJob.currency || 'CNY'}`
                      : '-'
                  }</Typography>
                  <Typography><strong>经验要求：</strong>{
                    selectedJob.min_experience && selectedJob.max_experience
                      ? `${selectedJob.min_experience}-${selectedJob.max_experience}年`
                      : selectedJob.min_experience ? `${selectedJob.min_experience}年以上` : '-'
                  }</Typography>
                  <Typography><strong>学历要求：</strong>{selectedJob.min_education || '-'}</Typography>
                </CardContent>
              </Card>
              {selectedJob.responsibilities && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Typography variant="subtitle2">岗位职责</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedJob.responsibilities}</Typography>
                  </CardContent>
                </Card>
              )}
              {selectedJob.requirements && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Typography variant="subtitle2">任职要求</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedJob.requirements}</Typography>
                  </CardContent>
                </Card>
              )}
              {selectedJob.benefits && (
                <Card variant="outlined">
                  <CardContent>
                    <Typography variant="subtitle2">福利待遇</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedJob.benefits}</Typography>
                  </CardContent>
                </Card>
              )}

              {/* Status Actions */}
              <Card variant="outlined" sx={{ mt: 2 }}>
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>状态操作</Typography>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 2 }}>
                    <Typography variant="body2">当前状态：</Typography>
                    <Chip
                      label={jobStatusText[selectedJob.status] || selectedJob.status}
                      color={jobStatusColors[selectedJob.status] || 'default'}
                    />
                  </Box>
                  {validJobTransitions[selectedJob.status]?.length > 0 && (
                    <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
                      {validJobTransitions[selectedJob.status].map((transition) => (
                        <Button
                          key={transition.value}
                          size="small"
                          variant="outlined"
                          onClick={() => handleUpdateStatus(selectedJob.id, transition.value)}
                          startIcon={
                            transition.icon === 'play' ? <PlayArrowIcon /> :
                            transition.icon === 'pause' ? <PauseIcon /> :
                            transition.icon === 'stop' ? <StopIcon /> :
                            transition.icon === 'check' ? <CheckCircleIcon /> :
                            <ReplayIcon />
                          }
                        >
                          {transition.label}
                        </Button>
                      ))}
                    </Box>
                  )}
                </CardContent>
              </Card>
            </>
          )}
        </Box>
      </Drawer>

      {/* Quick Status Change Menu */}
      <Menu
        anchorEl={statusMenuAnchor}
        open={Boolean(statusMenuAnchor)}
        onClose={handleStatusMenuClose}
      >
        {statusMenuJob && validJobTransitions[statusMenuJob.status]?.map((transition) => (
          <MenuItem
            key={transition.value}
            onClick={() => handleQuickStatusChange(transition.value)}
          >
            <ListItemIcon>
              {transition.icon === 'play' ? <PlayArrowIcon fontSize="small" /> :
               transition.icon === 'pause' ? <PauseIcon fontSize="small" /> :
               transition.icon === 'stop' ? <StopIcon fontSize="small" /> :
               transition.icon === 'check' ? <CheckCircleIcon fontSize="small" /> :
               <ReplayIcon fontSize="small" />}
            </ListItemIcon>
            <ListItemText>{transition.label}</ListItemText>
          </MenuItem>
        ))}
      </Menu>
    </Box>
  )
}
