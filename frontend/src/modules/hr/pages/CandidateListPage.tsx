import { useState, useEffect, useRef } from 'react'
import {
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
  Drawer,
  Typography,
  Card,
  CardContent,
  Chip,
  InputAdornment,
  Grid,
  Stepper,
  Step,
  StepLabel,
  LinearProgress,
  Menu,
  ListItemIcon,
  ListItemText,
} from '@mui/material'
import { Add as AddIcon, Search as SearchIcon, Refresh as RefreshIcon, Visibility as VisibilityIcon, Edit as EditIcon, Upload as UploadIcon, Download as DownloadIcon, Delete as DeleteIcon, MoreVert as MoreVertIcon, ArrowForward as ArrowForwardIcon, Cancel as CancelIcon } from '@mui/icons-material'
import { DataGrid, GridColDef } from '@mui/x-data-grid'
import { candidateApi, jobApi, applicationApi, type Candidate, type CandidateTrackLog, type CandidateAttachment, type Job } from '../api'
import { useToast, ConfirmDialog } from '@/components'
import { usePageActions } from '@/hooks/usePageActions'

const candidateStatusText: Record<string, string> = {
  resume_uploaded: '简历上传',
  screening: '筛选中',
  hr_intview: 'HR面试',
  internal_intview: '内部面试',
  project_intview: '项目面试',
  offer: 'Offer阶段',
  onboarding_confirmed: '入职确认',
  hired: '已入职',
  rejected: '已拒绝',
  withdrawn: '已撤回',
}

const candidateStatusColors: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  resume_uploaded: 'default',
  screening: 'primary',
  hr_intview: 'primary',
  internal_intview: 'primary',
  project_intview: 'primary',
  offer: 'warning',
  onboarding_confirmed: 'warning',
  hired: 'success',
  rejected: 'error',
  withdrawn: 'default',
}

const sourceText: Record<string, string> = {
  referral: '内部推荐',
  website: '招聘网站',
  recruiter: '猎头',
  linkedin: 'LinkedIn',
  other: '其他',
}

const jobStatusText: Record<string, string> = {
  draft: '草稿',
  open: '招聘中',
  closed: '已关闭',
  on_hold: '暂停',
  filled: '已招满',
}

// Valid status transitions
const validTransitions: Record<string, { value: string; label: string }[]> = {
  resume_uploaded: [
    { value: 'screening', label: '开始筛选' },
    { value: 'rejected', label: '拒绝' },
    { value: 'withdrawn', label: '撤回' },
  ],
  screening: [
    { value: 'hr_intview', label: '安排HR面试' },
    { value: 'rejected', label: '拒绝' },
    { value: 'withdrawn', label: '撤回' },
  ],
  hr_intview: [
    { value: 'internal_intview', label: '安排内部面试' },
    { value: 'rejected', label: '拒绝' },
    { value: 'withdrawn', label: '撤回' },
  ],
  internal_intview: [
    { value: 'project_intview', label: '安排项目面试' },
    { value: 'rejected', label: '拒绝' },
    { value: 'withdrawn', label: '撤回' },
  ],
  project_intview: [
    { value: 'offer', label: '发Offer' },
    { value: 'rejected', label: '拒绝' },
    { value: 'withdrawn', label: '撤回' },
  ],
  offer: [
    { value: 'onboarding_confirmed', label: '确认入职' },
    { value: 'rejected', label: '拒绝' },
    { value: 'withdrawn', label: '撤回' },
  ],
  onboarding_confirmed: [
    { value: 'hired', label: '完成入职' },
    { value: 'rejected', label: '拒绝' },
    { value: 'withdrawn', label: '撤回' },
  ],
  hired: [],
  rejected: [],
  withdrawn: [],
}

// Workflow steps for visual progress
const workflowSteps = [
  'resume_uploaded',
  'screening',
  'hr_intview',
  'internal_intview',
  'project_intview',
  'offer',
  'onboarding_confirmed',
  'hired',
]

export function CandidateListPage() {
  const [candidates, setCandidates] = useState<Candidate[]>([])
  const [loading, setLoading] = useState(false)
  const [searchName, setSearchName] = useState('')
  const [filterStatus, setFilterStatus] = useState<string>('')
  const [filterJobId, setFilterJobId] = useState<string>('')
  const [createModalVisible, setCreateModalVisible] = useState(false)
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [detailDrawerOpen, setDetailDrawerOpen] = useState(false)
  const [selectedCandidate, setSelectedCandidate] = useState<Candidate | null>(null)
  const [trackLogs, setTrackLogs] = useState<CandidateTrackLog[]>([])
  const [deleteConfirm, setDeleteConfirm] = useState<Candidate | null>(null)
  const [stageChangeNote, setStageChangeNote] = useState('')
  const [attachments, setAttachments] = useState<CandidateAttachment[]>([])
  const [uploadingFile, setUploadingFile] = useState(false)
  const [uploadProgress, setUploadProgress] = useState(0)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [statusMenuAnchor, setStatusMenuAnchor] = useState<null | HTMLElement>(null)
  const [statusMenuCandidate, setStatusMenuCandidate] = useState<Candidate | null>(null)
  const [formData, setFormData] = useState({
    name: '',
    phone: '',
    email: '',
    source: '',
    current_company: '',
    current_title: '',
    experience: '',
    expected_salary: '',
    resume_url: '',
    notes: '',
    job_id: '',
  })
  const [jobs, setJobs] = useState<Job[]>([])
  const toast = useToast()

  useEffect(() => {
    loadCandidates()
  }, [searchName, filterStatus, filterJobId])

  useEffect(() => {
    loadJobs()
  }, [])

  const loadCandidates = async () => {
    setLoading(true)
    try {
      const res = await candidateApi.list({
        name: searchName || undefined,
        status: filterStatus || undefined,
        job_id: filterJobId ? Number(filterJobId) : undefined,
        page_size: 100,
      })
      if (res.success && res.data) {
        setCandidates(res.data.items)
      }
    } catch {
      toast.error('加载候选人列表失败')
    } finally {
      setLoading(false)
    }
  }

  const loadJobs = async () => {
    try {
      const res = await jobApi.list({ page_size: 100 })
      if (res.success && res.data) {
        setJobs(res.data.items)
      }
    } catch {
      // Ignore job load error
    }
  }

  const loadTrackLogs = async (candidateId: number) => {
    try {
      const res = await candidateApi.getTrackLogs(candidateId)
      if (res.success && res.data) {
        setTrackLogs(res.data.items || [])
      }
    } catch {
      console.error('Failed to load track logs')
    }
  }

  const loadAttachments = async (candidateId: number) => {
    try {
      const res = await candidateApi.getAttachments(candidateId)
      if (res.success && res.data) {
        setAttachments(res.data || [])
      }
    } catch {
      console.error('Failed to load attachments')
    }
  }

  const handleFileUpload = async (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    if (!file || !selectedCandidate) return

    setUploadingFile(true)
    setUploadProgress(0)

    try {
      const formData = new FormData()
      formData.append('file', file)
      formData.append('name', file.name)
      formData.append('file_type', file.name.toLowerCase().endsWith('.pdf') ? 'resume' : 'other')

      // Simulate progress for UX
      const progressInterval = setInterval(() => {
        setUploadProgress(prev => Math.min(prev + 10, 90))
      }, 100)

      const res = await candidateApi.uploadAttachment(selectedCandidate.id, formData)

      clearInterval(progressInterval)
      setUploadProgress(100)

      if (res.success) {
        toast.success('文件上传成功')
        loadAttachments(selectedCandidate.id)
        // Refresh candidate to update resume_url if it's a resume
        const updated = await candidateApi.get(selectedCandidate.id)
        if (updated.success && updated.data) {
          setSelectedCandidate(updated.data)
          loadCandidates()
        }
      } else {
        toast.error(res.error?.message || '上传失败')
      }
    } catch {
      toast.error('文件上传失败')
    } finally {
      setUploadingFile(false)
      setUploadProgress(0)
      if (fileInputRef.current) {
        fileInputRef.current.value = ''
      }
    }
  }

  const handleDeleteAttachment = async (attachment: CandidateAttachment) => {
    if (!selectedCandidate) return
    try {
      const res = await candidateApi.deleteAttachment(selectedCandidate.id, attachment.id)
      if (res.success) {
        toast.success('文件删除成功')
        loadAttachments(selectedCandidate.id)
      } else {
        toast.error(res.error?.message || '删除失败')
      }
    } catch {
      toast.error('删除文件失败')
    }
  }

  const handleStatusMenuOpen = (event: React.MouseEvent<HTMLElement>, candidate: Candidate) => {
    setStatusMenuAnchor(event.currentTarget)
    setStatusMenuCandidate(candidate)
  }

  const handleStatusMenuClose = () => {
    setStatusMenuAnchor(null)
    setStatusMenuCandidate(null)
  }

  const handleQuickStatusChange = async (toStage: string) => {
    if (!statusMenuCandidate) return
    await handleChangeStage(statusMenuCandidate.id, toStage)
    handleStatusMenuClose()
  }

  const handleCreate = async () => {
    if (!formData.name || !formData.phone || !formData.source) {
      toast.error('请填写必填字段')
      return
    }
    try {
      const res = await candidateApi.create({
        name: formData.name,
        phone: formData.phone,
        email: formData.email || undefined,
        source: formData.source,
        current_company: formData.current_company || undefined,
        current_title: formData.current_title || undefined,
        experience: formData.experience ? Number(formData.experience) : undefined,
        expected_salary: formData.expected_salary ? Number(formData.expected_salary) : undefined,
        resume_url: formData.resume_url || undefined,
        notes: formData.notes || undefined,
      })
      if (res.success) {
        // If job_id is selected, create an application
        if (formData.job_id && res.data) {
          await applicationApi.create({
            candidate_id: res.data.id,
            job_id: Number(formData.job_id),
          })
        }
        toast.success('候选人创建成功')
        setCreateModalVisible(false)
        resetForm()
        loadCandidates()
      } else {
        toast.error(res.error?.message || '创建失败')
      }
    } catch {
      toast.error('创建候选人失败')
    }
  }

  const handleEdit = async () => {
    if (!selectedCandidate || !formData.name || !formData.phone) {
      toast.error('请填写必填字段')
      return
    }
    try {
      const res = await candidateApi.update(selectedCandidate.id, {
        name: formData.name,
        phone: formData.phone,
        email: formData.email || undefined,
        current_company: formData.current_company || undefined,
        current_title: formData.current_title || undefined,
        experience: formData.experience ? Number(formData.experience) : undefined,
        expected_salary: formData.expected_salary ? Number(formData.expected_salary) : undefined,
        resume_url: formData.resume_url || undefined,
        notes: formData.notes || undefined,
      })
      if (res.success) {
        // Handle job association change
        const currentApp = selectedCandidate.applications?.[0]
        const currentJobId = currentApp?.job_id || null
        const newJobId = formData.job_id ? Number(formData.job_id) : null

        if (newJobId !== currentJobId) {
          try {
            // Delete old application if exists
            if (currentApp) {
              await applicationApi.delete(currentApp.id)
            }
            // Create new application if job selected
            if (newJobId) {
              await applicationApi.create({
                candidate_id: selectedCandidate.id,
                job_id: newJobId,
              })
            }
          } catch (appError) {
            console.error('Failed to update application:', appError)
            toast.warning('候选人信息已更新，但职位关联更新失败')
          }
        }
        toast.success('候选人更新成功')
        setEditModalVisible(false)
        loadCandidates()
        // Refresh selected candidate
        const updated = await candidateApi.get(selectedCandidate.id)
        if (updated.success && updated.data) {
          setSelectedCandidate(updated.data)
        }
      } else {
        toast.error(res.error?.message || '更新失败')
      }
    } catch {
      toast.error('更新候选人失败')
    }
  }

  const handleViewDetail = async (candidate: Candidate) => {
    setSelectedCandidate(candidate)
    setDetailDrawerOpen(true)
    loadTrackLogs(candidate.id)
    loadAttachments(candidate.id)
  }

  const handleOpenEdit = (candidate: Candidate) => {
    setSelectedCandidate(candidate)
    // Get the first application's job_id if exists
    const currentJobId = candidate.applications?.[0]?.job_id
    setFormData({
      name: candidate.name,
      phone: candidate.phone,
      email: candidate.email || '',
      source: candidate.source,
      current_company: candidate.current_company || '',
      current_title: candidate.current_title || '',
      experience: candidate.experience ? String(candidate.experience) : '',
      expected_salary: candidate.expected_salary ? String(candidate.expected_salary) : '',
      resume_url: candidate.resume_url || '',
      notes: candidate.notes || '',
      job_id: currentJobId ? String(currentJobId) : '',
    })
    setEditModalVisible(true)
  }

  const handleChangeStage = async (candidateId: number, toStage: string, note?: string) => {
    try {
      const res = await candidateApi.changeStage(candidateId, { to_stage: toStage, note })
      if (res.success) {
        toast.success('状态更新成功')
        loadCandidates()
        if (selectedCandidate?.id === candidateId) {
          loadTrackLogs(candidateId)
          // Refresh selected candidate
          const updated = await candidateApi.get(candidateId)
          if (updated.success && updated.data) {
            setSelectedCandidate(updated.data)
          }
        }
      } else {
        toast.error(res.error?.message || '更新失败')
      }
    } catch {
      toast.error('更新状态失败')
    }
  }

  const resetForm = () => {
    setFormData({
      name: '',
      phone: '',
      email: '',
      source: '',
      current_company: '',
      current_title: '',
      experience: '',
      expected_salary: '',
      resume_url: '',
      notes: '',
      job_id: '',
    })
  }

  // Get workflow step index
  const getActiveStep = (status: string) => {
    const idx = workflowSteps.indexOf(status)
    return idx >= 0 ? idx : 0
  }

  const columns: GridColDef[] = [
    { field: 'name', headerName: '姓名', width: 100 },
    { field: 'phone', headerName: '电话', width: 130 },
    { field: 'email', headerName: '邮箱', flex: 1.5, minWidth: 150, valueGetter: (value) => value || '-' },
    { field: 'source', headerName: '来源', width: 100, valueGetter: (value) => sourceText[value] || value },
    {
      field: 'status',
      headerName: '状态',
      width: 120,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip label={candidateStatusText[params.value] || params.value} color={candidateStatusColors[params.value] || 'default'} size="small" />
        </Box>
      ),
    },
    {
      field: 'job',
      headerName: '关联职位',
      flex: 1,
      minWidth: 120,
      valueGetter: (_, row) => {
        const app = row.applications?.[0]
        return app?.job?.title || '-'
      },
    },
    { field: 'current_company', headerName: '当前公司', width: 150, valueGetter: (value) => value || '-' },
    {
      field: 'expected_salary',
      headerName: '期望薪资',
      width: 120,
      valueGetter: (_, row) => row.expected_salary ? `${row.expected_salary}${row.currency || 'CNY'}` : '-',
    },
    { field: 'created_at', headerName: '创建时间', width: 160, valueGetter: (value) => (value as string)?.slice(0, 10) || '-' },
    {
      field: 'actions',
      headerName: '操作',
      width: 200,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Candidate
        const transitions = validTransitions[row.status] || []
        const canEdit = !['offer', 'onboarding_confirmed', 'hired'].includes(row.status)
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
              <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, row)} title="快速操作">
                <MoreVertIcon fontSize="small" />
              </IconButton>
            )}
          </Box>
        )
      },
    },
  ]

  usePageActions(
    <>
      <Button startIcon={<RefreshIcon />} onClick={loadCandidates}>刷新</Button>
      <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateModalVisible(true)}>新建候选人</Button>
    </>
  )

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: 'calc(100vh - 80px)' }}>

      <Card sx={{ flex: 1, display: 'flex', flexDirection: 'column', overflow: 'hidden' }}>
        <CardContent sx={{ flexShrink: 0 }}>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
            <TextField
              placeholder="搜索姓名"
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
              <InputLabel>状态</InputLabel>
              <Select value={filterStatus} label="状态" onChange={(e) => setFilterStatus(e.target.value)}>
                <MenuItem value="">全部</MenuItem>
                {Object.entries(candidateStatusText).map(([value, label]) => (
                  <MenuItem key={value} value={value}>{label}</MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl size="small" sx={{ minWidth: 200 }}>
              <InputLabel>关联职位</InputLabel>
              <Select value={filterJobId} label="关联职位" onChange={(e) => setFilterJobId(e.target.value)}>
                <MenuItem value="">全部</MenuItem>
                {jobs.map((job) => (
                  <MenuItem key={job.id} value={job.id}>
                    {job.title} {job.department?.name ? `(${job.department.name})` : ''}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Box>
        </CardContent>

        <Box sx={{ flex: 1, px: 2, pb: 2, minHeight: 0 }}>
          <DataGrid
            rows={candidates}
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
        <DialogTitle>新建候选人</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="姓名"
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="电话"
                  required
                  value={formData.phone}
                  onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="邮箱"
                  value={formData.email}
                  onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth required>
                  <InputLabel>来源</InputLabel>
                  <Select
                    value={formData.source}
                    label="来源"
                    onChange={(e) => setFormData({ ...formData, source: e.target.value })}
                  >
                    {Object.entries(sourceText).map(([value, label]) => (
                      <MenuItem key={value} value={value}>{label}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="当前公司"
                  value={formData.current_company}
                  onChange={(e) => setFormData({ ...formData, current_company: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="当前职位"
                  value={formData.current_title}
                  onChange={(e) => setFormData({ ...formData, current_title: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="工作年限"
                  type="number"
                  value={formData.experience}
                  onChange={(e) => setFormData({ ...formData, experience: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="期望薪资"
                  type="number"
                  value={formData.expected_salary}
                  onChange={(e) => setFormData({ ...formData, expected_salary: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>关联职位</InputLabel>
                  <Select
                    value={formData.job_id}
                    label="关联职位"
                    onChange={(e) => setFormData({ ...formData, job_id: e.target.value })}
                  >
                    <MenuItem value="">无</MenuItem>
                    {jobs.map((job) => (
                      <MenuItem key={job.id} value={job.id}>
                        {job.title} {job.department?.name ? `(${job.department.name})` : ''} [{jobStatusText[job.status] || job.status}]
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="简历链接"
                  value={formData.resume_url}
                  onChange={(e) => setFormData({ ...formData, resume_url: e.target.value })}
                  fullWidth
                  helperText="请输入简历文件的URL链接（如网盘链接、文档链接等）"
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="备注"
                  multiline
                  rows={3}
                  value={formData.notes}
                  onChange={(e) => setFormData({ ...formData, notes: e.target.value })}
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
        <DialogTitle>编辑候选人</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="姓名"
                  required
                  value={formData.name}
                  onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="电话"
                  required
                  value={formData.phone}
                  onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="邮箱"
                  value={formData.email}
                  onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="当前公司"
                  value={formData.current_company}
                  onChange={(e) => setFormData({ ...formData, current_company: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="当前职位"
                  value={formData.current_title}
                  onChange={(e) => setFormData({ ...formData, current_title: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="工作年限"
                  type="number"
                  value={formData.experience}
                  onChange={(e) => setFormData({ ...formData, experience: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label="期望薪资"
                  type="number"
                  value={formData.expected_salary}
                  onChange={(e) => setFormData({ ...formData, expected_salary: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>关联职位</InputLabel>
                  <Select
                    value={formData.job_id}
                    label="关联职位"
                    onChange={(e) => setFormData({ ...formData, job_id: e.target.value })}
                  >
                    <MenuItem value="">无</MenuItem>
                    {jobs.map((job) => (
                      <MenuItem key={job.id} value={job.id}>
                        {job.title} {job.department?.name ? `(${job.department.name})` : ''} [{jobStatusText[job.status] || job.status}]
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="简历链接"
                  value={formData.resume_url}
                  onChange={(e) => setFormData({ ...formData, resume_url: e.target.value })}
                  fullWidth
                  helperText="请输入简历文件的URL链接"
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label="备注"
                  multiline
                  rows={3}
                  value={formData.notes}
                  onChange={(e) => setFormData({ ...formData, notes: e.target.value })}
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

      {/* Detail Drawer */}
      <Drawer open={detailDrawerOpen} onClose={() => setDetailDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 500, p: 2, overflowY: 'auto', height: '100%' }}>
          {selectedCandidate && (
            <>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
                <Typography variant="h6">
                  候选人详情 - {selectedCandidate.name}
                </Typography>
                {!['offer', 'onboarding_confirmed', 'hired'].includes(selectedCandidate.status) && (
                  <Button size="small" startIcon={<EditIcon />} onClick={() => { setDetailDrawerOpen(false); handleOpenEdit(selectedCandidate); }}>
                    编辑
                  </Button>
                )}
              </Box>

              {/* Workflow Progress */}
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>招聘流程</Typography>
                  <Stepper activeStep={getActiveStep(selectedCandidate.status)} alternativeLabel>
                    {workflowSteps.slice(0, -1).map((step) => (
                      <Step key={step}>
                        <StepLabel>{candidateStatusText[step]}</StepLabel>
                      </Step>
                    ))}
                  </Stepper>
                </CardContent>
              </Card>

              {/* Basic Info */}
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>基本信息</Typography>
                  <Grid container spacing={1}>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>电话：</strong>{selectedCandidate.phone}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>邮箱：</strong>{selectedCandidate.email || '-'}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>来源：</strong>{sourceText[selectedCandidate.source] || selectedCandidate.source}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>当前公司：</strong>{selectedCandidate.current_company || '-'}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>当前职位：</strong>{selectedCandidate.current_title || '-'}</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>工作年限：</strong>{selectedCandidate.experience || '-'}年</Typography>
                    </Grid>
                    <Grid size={{ xs: 6 }}>
                      <Typography variant="body2"><strong>期望薪资：</strong>{selectedCandidate.expected_salary || '-'}</Typography>
                    </Grid>
                  </Grid>
                </CardContent>
              </Card>

              {/* Resume & Attachments */}
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1 }}>
                    <Typography variant="subtitle2">简历与附件</Typography>
                    <Box>
                      <input
                        type="file"
                        ref={fileInputRef}
                        onChange={handleFileUpload}
                        accept=".pdf,.doc,.docx,.png,.jpg,.jpeg"
                        style={{ display: 'none' }}
                      />
                      <Button
                        size="small"
                        variant="outlined"
                        startIcon={<UploadIcon />}
                        onClick={() => fileInputRef.current?.click()}
                        disabled={uploadingFile}
                      >
                        上传文件
                      </Button>
                    </Box>
                  </Box>

                  {uploadingFile && (
                    <Box sx={{ mb: 2 }}>
                      <LinearProgress variant="determinate" value={uploadProgress} />
                      <Typography variant="caption" color="text.secondary">
                        上传中... {uploadProgress}%
                      </Typography>
                    </Box>
                  )}

                  {/* Resume URL if exists */}
                  {selectedCandidate.resume_url && (
                    <Box sx={{ mb: 2, p: 1, bgcolor: 'action.hover', borderRadius: 1 }}>
                      <Typography variant="caption" color="text.secondary">简历链接</Typography>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 0.5 }}>
                        <Button
                          variant="text"
                          size="small"
                          startIcon={<VisibilityIcon />}
                          onClick={() => window.open(selectedCandidate.resume_url!, '_blank')}
                        >
                          查看简历
                        </Button>
                        <Typography variant="caption" color="text.secondary" sx={{ overflow: 'hidden', textOverflow: 'ellipsis' }}>
                          {selectedCandidate.resume_url}
                        </Typography>
                      </Box>
                    </Box>
                  )}

                  {/* Attachments list */}
                  {attachments.length > 0 ? (
                    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
                      {attachments.map((att) => (
                        <Box
                          key={att.id}
                          sx={{
                            p: 1,
                            border: '1px solid',
                            borderColor: 'divider',
                            borderRadius: 1,
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'space-between',
                          }}
                        >
                          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flex: 1, minWidth: 0 }}>
                            <Typography variant="body2" sx={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                              {att.name}
                            </Typography>
                            {att.file_type && (
                              <Chip label={att.file_type} size="small" variant="outlined" />
                            )}
                            {att.file_size && (
                              <Typography variant="caption" color="text.secondary">
                                ({(att.file_size / 1024).toFixed(1)} KB)
                              </Typography>
                            )}
                          </Box>
                          <Box sx={{ display: 'flex', gap: 0.5 }}>
                            {att.file_url && (
                              <IconButton size="small" onClick={() => window.open(att.file_url!, '_blank')}>
                                <DownloadIcon fontSize="small" />
                              </IconButton>
                            )}
                            <IconButton size="small" color="error" onClick={() => handleDeleteAttachment(att)}>
                              <DeleteIcon fontSize="small" />
                            </IconButton>
                          </Box>
                        </Box>
                      ))}
                    </Box>
                  ) : (
                    !selectedCandidate.resume_url && (
                      <Typography variant="body2" color="text.secondary">
                        暂无简历或附件，请上传或编辑添加简历链接
                      </Typography>
                    )
                  )}
                </CardContent>
              </Card>

              {/* Status & Actions */}
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>状态操作</Typography>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 2 }}>
                    <Typography variant="body2">当前状态：</Typography>
                    <Chip
                      label={candidateStatusText[selectedCandidate.status] || selectedCandidate.status}
                      color={candidateStatusColors[selectedCandidate.status] || 'default'}
                    />
                  </Box>
                  {validTransitions[selectedCandidate.status]?.length > 0 && (
                    <>
                      <TextField
                        label="操作备注（可选）"
                        size="small"
                        value={stageChangeNote}
                        onChange={(e) => setStageChangeNote(e.target.value)}
                        fullWidth
                        sx={{ mb: 1 }}
                      />
                      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1 }}>
                        {validTransitions[selectedCandidate.status].map((transition) => (
                          <Button
                            key={transition.value}
                            size="small"
                            variant={transition.value === 'rejected' ? 'outlined' : 'contained'}
                            color={transition.value === 'rejected' ? 'error' : 'primary'}
                            onClick={() => {
                              handleChangeStage(selectedCandidate.id, transition.value, stageChangeNote || undefined)
                              setStageChangeNote('')
                            }}
                          >
                            {transition.label}
                          </Button>
                        ))}
                      </Box>
                    </>
                  )}
                  {selectedCandidate.status === 'hired' && (
                    <Alert severity="success">候选人已成功入职</Alert>
                  )}
                  {selectedCandidate.status === 'rejected' && (
                    <Alert severity="error">候选人已被拒绝</Alert>
                  )}
                  {selectedCandidate.status === 'withdrawn' && (
                    <Alert severity="warning">候选人已撤回</Alert>
                  )}
                </CardContent>
              </Card>

              {/* Track Logs */}
              <Card variant="outlined">
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>流转记录</Typography>
                  {trackLogs.length > 0 ? (
                    trackLogs.map((log) => (
                      <Box key={log.id} sx={{ mb: 2, borderBottom: '1px solid #eee', pb: 1 }}>
                        <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
                          <Typography variant="body2"><strong>{log.action}</strong></Typography>
                          <Typography variant="caption" color="text.secondary">
                            {new Date(log.created_at).toLocaleString()}
                          </Typography>
                        </Box>
                        {log.from_stage && log.to_stage && (
                          <Typography variant="caption" sx={{ display: 'block' }}>
                            {candidateStatusText[log.from_stage] || log.from_stage} → {candidateStatusText[log.to_stage] || log.to_stage}
                          </Typography>
                        )}
                        {log.note && (
                          <Typography variant="caption" color="text.secondary" sx={{ display: 'block' }}>
                            备注: {log.note}
                          </Typography>
                        )}
                      </Box>
                    ))
                  ) : (
                    <Typography variant="body2" color="text.secondary">暂无记录</Typography>
                  )}
                </CardContent>
              </Card>
            </>
          )}
        </Box>
      </Drawer>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title="删除候选人"
        message={`确定要删除 "${deleteConfirm?.name}" 吗？`}
        onConfirm={() => deleteConfirm && handleChangeStage(deleteConfirm.id, 'rejected')}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText="拒绝"
      />

      {/* Quick Status Change Menu */}
      <Menu
        anchorEl={statusMenuAnchor}
        open={Boolean(statusMenuAnchor)}
        onClose={handleStatusMenuClose}
      >
        {statusMenuCandidate && validTransitions[statusMenuCandidate.status]?.map((transition) => (
          <MenuItem
            key={transition.value}
            onClick={() => handleQuickStatusChange(transition.value)}
            sx={{ color: transition.value === 'rejected' ? 'error.main' : 'inherit' }}
          >
            <ListItemIcon>
              {transition.value === 'rejected' ? (
                <CancelIcon fontSize="small" color="error" />
              ) : transition.value === 'withdrawn' ? (
                <CancelIcon fontSize="small" color="warning" />
              ) : (
                <ArrowForwardIcon fontSize="small" color="primary" />
              )}
            </ListItemIcon>
            <ListItemText>{transition.label}</ListItemText>
          </MenuItem>
        ))}
      </Menu>
    </Box>
  )
}

// Import Alert component
import { Alert } from '@mui/material'
