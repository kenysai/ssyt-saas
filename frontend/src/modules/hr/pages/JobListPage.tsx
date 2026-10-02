import { useState, useMemo, useCallback, useEffect } from 'react'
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
import { GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { jobApi, type Job, type CreateJobRequest } from '../api'
import { departmentApi } from '@/modules/organization/api'
import type { Department } from '@/modules/organization/api'
import { useToast, ConfirmDialog, DataTable, ListPageShell } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { apiErrorMessage } from '@/utils/password'

const jobStatusColors: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  draft: 'default',
  open: 'primary',
  closed: 'default',
  on_hold: 'warning',
  filled: 'success',
}

export function JobListPage() {
  const { t } = useTranslation()

  const jobStatusText: Record<string, string> = useMemo(() => ({
    draft: t('hr.job.status.draft'),
    open: t('hr.job.status.open'),
    closed: t('hr.job.status.closed'),
    on_hold: t('hr.job.status.on_hold'),
    filled: t('hr.job.status.filled'),
  }), [t])

  const employmentTypeText: Record<string, string> = useMemo(() => ({
    full_time: t('hr.job.employmentType.full_time'),
    part_time: t('hr.job.employmentType.part_time'),
    contract: t('hr.job.employmentType.contract'),
    internship: t('hr.job.employmentType.internship'),
  }), [t])

  // Valid status transitions for jobs
  const validJobTransitions: Record<string, { value: string; label: string; icon: string }[]> = useMemo(() => ({
    draft: [
      { value: 'open', label: t('hr.job.transition.publish'), icon: 'play' },
    ],
    open: [
      { value: 'on_hold', label: t('hr.job.transition.pause'), icon: 'pause' },
      { value: 'closed', label: t('hr.job.transition.close'), icon: 'stop' },
      { value: 'filled', label: t('hr.job.transition.fill'), icon: 'check' },
    ],
    on_hold: [
      { value: 'open', label: t('hr.job.transition.resume'), icon: 'play' },
      { value: 'closed', label: t('hr.job.transition.close'), icon: 'stop' },
    ],
    closed: [
      { value: 'open', label: t('hr.job.transition.reopen'), icon: 'replay' },
    ],
    filled: [
      { value: 'open', label: t('hr.job.transition.reopen'), icon: 'replay' },
    ],
  }), [t])

  const [searchTitle, setSearchTitle] = useState('')
  const [filterStatus, setFilterStatus] = useState<string>('')
  const [filterDepartment, setFilterDepartment] = useState<string>('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const debouncedSearchTitle = useDebouncedValue(searchTitle)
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
  const toast = useToast()
  const queryClient = useQueryClient()
  const canEditHr = useAuthStore(s => s.hasPermission)('hr:edit')

  const resetPage = () => setPaginationModel(m => ({ ...m, page: 0 }))

  const { data: jobsData, isFetching: loading, isError: listError } = useQuery({
    queryKey: ['jobs', { title: debouncedSearchTitle, status: filterStatus, department_id: filterDepartment }, paginationModel],
    queryFn: () => jobApi.list({
      title: debouncedSearchTitle || undefined,
      status: filterStatus || undefined,
      department_id: filterDepartment ? Number(filterDepartment) : undefined,
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })
  useEffect(() => {
    if (listError) toast.error(t('hr.job.toast.loadFailed'))
  }, [listError, toast, t])
  const jobs = jobsData?.success ? jobsData.data.items : []
  const total = jobsData?.success ? jobsData.data.total : 0

  const { data: deptTreeData } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: departmentApi.tree,
  })
  const departments = useMemo(() => {
    const flattenDepartments = (deps: Department[], result: Department[] = []): Department[] => {
      for (const dep of deps) {
        result.push(dep)
        if (dep.children?.length) {
          flattenDepartments(dep.children, result)
        }
      }
      return result
    }
    return deptTreeData?.success ? flattenDepartments(deptTreeData.data.departments) : []
  }, [deptTreeData])

  const invalidateJobs = () => queryClient.invalidateQueries({ queryKey: ['jobs'] })

  // Re-fetch the job shown in the drawer after it changed.
  const refreshSelectedJob = async (id: number) => {
    try {
      const updated = await jobApi.get(id)
      if (updated.success && updated.data) {
        setSelectedJob(updated.data)
      }
    } catch {
      // keep the previous snapshot
    }
  }

  const toJobRequest = (data: typeof formData): CreateJobRequest => ({
    title: data.title,
    code: data.code || undefined,
    department_id: data.department_id ? Number(data.department_id) : undefined,
    location: data.location || undefined,
    employment_type: data.employment_type,
    headcount: data.headcount,
    min_salary: data.min_salary ? Number(data.min_salary) : undefined,
    max_salary: data.max_salary ? Number(data.max_salary) : undefined,
    currency: data.currency,
    min_experience: data.min_experience ? Number(data.min_experience) : undefined,
    max_experience: data.max_experience ? Number(data.max_experience) : undefined,
    min_education: data.min_education || undefined,
    responsibilities: data.responsibilities || undefined,
    requirements: data.requirements || undefined,
    benefits: data.benefits || undefined,
  })

  const createMutation = useMutation({
    mutationFn: (data: CreateJobRequest) => jobApi.create(data),
    onSuccess: () => {
      toast.success(t('hr.job.toast.createSuccess'))
      setCreateModalVisible(false)
      resetForm()
      invalidateJobs()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('hr.job.toast.createFailed'))),
  })

  const handleCreate = () => {
    if (!formData.title || !formData.employment_type) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    createMutation.mutate(toJobRequest(formData))
  }

  const statusMutation = useMutation({
    mutationFn: ({ id, status }: { id: number; status: string }) => jobApi.updateStatus(id, status),
    onSuccess: (_, { id }) => {
      toast.success(t('hr.job.toast.statusSuccess'))
      invalidateJobs()
      if (selectedJob?.id === id) {
        refreshSelectedJob(id)
      }
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('hr.job.toast.statusFailed'))),
  })

  const handleUpdateStatus = (id: number, status: string) => statusMutation.mutate({ id, status })

  const handleStatusMenuOpen = useCallback((event: React.MouseEvent<HTMLElement>, job: Job) => {
    setStatusMenuAnchor(event.currentTarget)
    setStatusMenuJob(job)
  }, [])

  const handleStatusMenuClose = () => {
    setStatusMenuAnchor(null)
    setStatusMenuJob(null)
  }

  const handleQuickStatusChange = (status: string) => {
    if (!statusMenuJob) return
    handleUpdateStatus(statusMenuJob.id, status)
    handleStatusMenuClose()
  }

  const deleteMutation = useMutation({
    mutationFn: (id: number) => jobApi.delete(id),
    onSuccess: () => {
      toast.success(t('hr.job.toast.deleteSuccess'))
      setDeleteConfirm(null)
      invalidateJobs()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('hr.job.toast.deleteFailed'))),
  })

  const updateMutation = useMutation({
    mutationFn: ({ id, data }: { id: number; data: CreateJobRequest }) => jobApi.update(id, data),
    onSuccess: (_, { id }) => {
      toast.success(t('hr.job.toast.updateSuccess'))
      setEditModalVisible(false)
      invalidateJobs()
      refreshSelectedJob(id)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('hr.job.toast.updateFailed'))),
  })

  const handleEdit = () => {
    if (!selectedJob || !formData.title || !formData.employment_type) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    updateMutation.mutate({ id: selectedJob.id, data: toJobRequest(formData) })
  }

  const handleOpenEdit = useCallback((job: Job) => {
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
  }, [])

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

  const handleViewDetail = useCallback(async (job: Job) => {
    try {
      const res = await jobApi.get(job.id)
      if (res.success && res.data) {
        setSelectedJob(res.data)
        setDetailDrawerOpen(true)
      }
    } catch {
      toast.error(t('hr.job.toast.detailFailed'))
    }
  }, [toast, t])

  const columns: GridColDef[] = useMemo(() => [
    { field: 'code', headerName: t('hr.job.column.code'), width: 100, valueGetter: (value) => value || '-' },
    { field: 'title', headerName: t('hr.job.column.title'), flex: 1.5, minWidth: 160 },
    {
      field: 'department',
      headerName: t('hr.job.column.department'),
      flex: 1,
      minWidth: 100,
      valueGetter: (_, row) => row.department?.name || '-',
    },
    { field: 'location', headerName: t('hr.job.column.location'), width: 100, valueGetter: (value) => value || '-' },
    {
      field: 'employment_type',
      headerName: t('hr.job.column.type'),
      width: 80,
      valueGetter: (value) => employmentTypeText[value] || value,
    },
    {
      field: 'status',
      headerName: t('hr.job.column.status'),
      width: 100,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip label={jobStatusText[params.value] || params.value} color={jobStatusColors[params.value] || 'default'} size="small" />
        </Box>
      ),
    },
    {
      field: 'headcount',
      headerName: t('hr.job.column.headcount'),
      width: 100,
      valueGetter: (_, row) => `${row.filled_count}/${row.headcount}`,
    },
    {
      field: 'salary',
      headerName: t('hr.job.column.salaryRange'),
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
      headerName: t('common.label.actions'),
      width: 250,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Job
        const transitions = validJobTransitions[row.status] || []
        const canEdit = row.status === 'closed' || row.status === 'draft'
        return (
          <Box sx={{ display: 'flex', gap: 0.5, alignItems: 'center', height: '100%' }}>
            <IconButton size="small" onClick={() => handleViewDetail(row)} title={t('common.action.viewDetail')}>
              <VisibilityIcon fontSize="small" />
            </IconButton>
            {canEditHr && canEdit && (
              <IconButton size="small" onClick={() => handleOpenEdit(row)} title={t('common.action.edit')}>
                <EditIcon fontSize="small" />
              </IconButton>
            )}
            {canEditHr && transitions.length > 0 && (
              <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, row)} title={t('hr.job.action.statusOp')}>
                <MoreVertIcon fontSize="small" />
              </IconButton>
            )}
            {canEditHr && (
              <IconButton size="small" color="error" onClick={() => setDeleteConfirm(row)} title={t('common.action.delete')}>
                <DeleteIcon fontSize="small" />
              </IconButton>
            )}
          </Box>
        )
      },
    },
  ], [t, employmentTypeText, jobStatusText, validJobTransitions, canEditHr, handleViewDetail, handleOpenEdit, handleStatusMenuOpen])

  return (
    <ListPageShell
      actions={
        <>
          <Button startIcon={<RefreshIcon />} onClick={invalidateJobs}>{t('common.action.refresh')}</Button>
          {canEditHr && (
            <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateModalVisible(true)}>{t('hr.job.action.create')}</Button>
          )}
        </>
      }
      filters={
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
          <TextField
            placeholder={t('hr.job.filter.searchTitle')}
            size="small"
            value={searchTitle}
            onChange={(e) => { setSearchTitle(e.target.value); resetPage() }}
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
            <InputLabel>{t('common.label.status')}</InputLabel>
            <Select value={filterStatus} label={t('common.label.status')} onChange={(e) => { setFilterStatus(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.label.all')}</MenuItem>
              {Object.entries(jobStatusText).map(([value, label]) => (
                <MenuItem key={value} value={value}>{label}</MenuItem>
              ))}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 150 }}>
            <InputLabel>{t('common.label.department')}</InputLabel>
            <Select value={filterDepartment} label={t('common.label.department')} onChange={(e) => { setFilterDepartment(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.label.all')}</MenuItem>
              {departments.map((dep) => (
                <MenuItem key={dep.id} value={dep.id}>{dep.name}</MenuItem>
              ))}
            </Select>
          </FormControl>
        </Box>
      }
    >
      <DataTable
        rows={jobs}
        columns={columns}
        rowCount={total}
        paginationMode="server"
        paginationModel={paginationModel}
        onPaginationModelChange={setPaginationModel}
        loading={loading}
      />

      {/* Create Dialog */}
      <Dialog open={createModalVisible} onClose={() => setCreateModalVisible(false)} maxWidth="md" fullWidth>
        <DialogTitle>{t('hr.job.dialog.create')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.title')}
                  required
                  value={formData.title}
                  onChange={(e) => setFormData({ ...formData, title: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.code')}
                  value={formData.code}
                  onChange={(e) => setFormData({ ...formData, code: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('hr.job.field.department')}</InputLabel>
                  <Select
                    value={formData.department_id}
                    label={t('hr.job.field.department')}
                    onChange={(e) => setFormData({ ...formData, department_id: e.target.value })}
                  >
                    <MenuItem value="">{t('common.label.none')}</MenuItem>
                    {departments.map((dep) => (
                      <MenuItem key={dep.id} value={dep.id}>{dep.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.location')}
                  value={formData.location}
                  onChange={(e) => setFormData({ ...formData, location: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth required>
                  <InputLabel>{t('hr.job.field.employmentType')}</InputLabel>
                  <Select
                    value={formData.employment_type}
                    label={t('hr.job.field.employmentType')}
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
                  label={t('hr.job.field.headcount')}
                  type="number"
                  value={formData.headcount}
                  onChange={(e) => setFormData({ ...formData, headcount: Number(e.target.value) })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('hr.job.field.education')}</InputLabel>
                  <Select
                    value={formData.min_education}
                    label={t('hr.job.field.education')}
                    onChange={(e) => setFormData({ ...formData, min_education: e.target.value })}
                  >
                    <MenuItem value="">{t('common.label.none')}</MenuItem>
                    <MenuItem value="high_school">{t('hr.job.education.high_school')}</MenuItem>
                    <MenuItem value="bachelor">{t('hr.job.education.bachelor')}</MenuItem>
                    <MenuItem value="master">{t('hr.job.education.master')}</MenuItem>
                    <MenuItem value="doctor">{t('hr.job.education.doctor')}</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('hr.job.field.responsibilities')}
                  multiline
                  rows={4}
                  value={formData.responsibilities}
                  onChange={(e) => setFormData({ ...formData, responsibilities: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('hr.job.field.requirements')}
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
          <Button onClick={() => setCreateModalVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleCreate} disabled={createMutation.isPending}>{t('common.action.create')}</Button>
        </DialogActions>
      </Dialog>

      {/* Edit Dialog */}
      <Dialog open={editModalVisible} onClose={() => setEditModalVisible(false)} maxWidth="md" fullWidth>
        <DialogTitle>{t('hr.job.dialog.edit')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.title')}
                  required
                  value={formData.title}
                  onChange={(e) => setFormData({ ...formData, title: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.code')}
                  value={formData.code}
                  onChange={(e) => setFormData({ ...formData, code: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('hr.job.field.department')}</InputLabel>
                  <Select
                    value={formData.department_id}
                    label={t('hr.job.field.department')}
                    onChange={(e) => setFormData({ ...formData, department_id: e.target.value })}
                  >
                    <MenuItem value="">{t('common.label.none')}</MenuItem>
                    {departments.map((dep) => (
                      <MenuItem key={dep.id} value={dep.id}>{dep.name}</MenuItem>
                    ))}
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.location')}
                  value={formData.location}
                  onChange={(e) => setFormData({ ...formData, location: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth required>
                  <InputLabel>{t('hr.job.field.employmentType')}</InputLabel>
                  <Select
                    value={formData.employment_type}
                    label={t('hr.job.field.employmentType')}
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
                  label={t('hr.job.field.headcount')}
                  type="number"
                  value={formData.headcount}
                  onChange={(e) => setFormData({ ...formData, headcount: Number(e.target.value) })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.minSalary')}
                  type="number"
                  value={formData.min_salary}
                  onChange={(e) => setFormData({ ...formData, min_salary: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.maxSalary')}
                  type="number"
                  value={formData.max_salary}
                  onChange={(e) => setFormData({ ...formData, max_salary: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.minExperience')}
                  type="number"
                  value={formData.min_experience}
                  onChange={(e) => setFormData({ ...formData, min_experience: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  label={t('hr.job.field.maxExperience')}
                  type="number"
                  value={formData.max_experience}
                  onChange={(e) => setFormData({ ...formData, max_experience: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth>
                  <InputLabel>{t('hr.job.field.education')}</InputLabel>
                  <Select
                    value={formData.min_education}
                    label={t('hr.job.field.education')}
                    onChange={(e) => setFormData({ ...formData, min_education: e.target.value })}
                  >
                    <MenuItem value="">{t('common.label.none')}</MenuItem>
                    <MenuItem value="high_school">{t('hr.job.education.high_school')}</MenuItem>
                    <MenuItem value="bachelor">{t('hr.job.education.bachelor')}</MenuItem>
                    <MenuItem value="master">{t('hr.job.education.master')}</MenuItem>
                    <MenuItem value="doctor">{t('hr.job.education.doctor')}</MenuItem>
                  </Select>
                </FormControl>
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('hr.job.field.responsibilities')}
                  multiline
                  rows={4}
                  value={formData.responsibilities}
                  onChange={(e) => setFormData({ ...formData, responsibilities: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('hr.job.field.requirements')}
                  multiline
                  rows={4}
                  value={formData.requirements}
                  onChange={(e) => setFormData({ ...formData, requirements: e.target.value })}
                  fullWidth
                />
              </Grid>
              <Grid size={{ xs: 12 }}>
                <TextField
                  label={t('hr.job.field.benefits')}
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
          <Button onClick={() => setEditModalVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleEdit} disabled={updateMutation.isPending}>{t('common.action.save')}</Button>
        </DialogActions>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('hr.job.dialog.delete')}
        message={t('hr.job.dialog.deleteConfirm', { name: deleteConfirm?.title })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />

      {/* Detail Drawer */}
      <Drawer open={detailDrawerOpen} onClose={() => setDetailDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 400, p: 2 }}>
          {selectedJob && (
            <>
              <Typography variant="h6" sx={{ mb: 2 }}>
                {t('hr.job.detail.title', { name: selectedJob.title })}
              </Typography>
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography><strong>{t('hr.job.detail.code')}</strong>{selectedJob.code || '-'}</Typography>
                  <Typography><strong>{t('hr.job.detail.department')}</strong>{selectedJob.department?.name || '-'}</Typography>
                  <Typography><strong>{t('hr.job.detail.location')}</strong>{selectedJob.location || '-'}</Typography>
                  <Typography><strong>{t('hr.job.detail.type')}</strong>{employmentTypeText[selectedJob.employment_type] || selectedJob.employment_type}</Typography>
                  <Typography><strong>{t('hr.job.detail.status')}</strong>{jobStatusText[selectedJob.status] || selectedJob.status}</Typography>
                  <Typography><strong>{t('hr.job.detail.headcount')}</strong>{selectedJob.filled_count}/{selectedJob.headcount}</Typography>
                  <Typography><strong>{t('hr.job.detail.salaryRange')}</strong>{
                    selectedJob.min_salary && selectedJob.max_salary
                      ? `${selectedJob.min_salary}-${selectedJob.max_salary} ${selectedJob.currency || 'CNY'}`
                      : '-'
                  }</Typography>
                  <Typography><strong>{t('hr.job.detail.experience')}</strong>{
                    selectedJob.min_experience && selectedJob.max_experience
                      ? t('hr.job.detail.experienceRange', { min: selectedJob.min_experience, max: selectedJob.max_experience })
                      : selectedJob.min_experience
                      ? t('hr.job.detail.experienceMin', { min: selectedJob.min_experience })
                      : '-'
                  }</Typography>
                  <Typography><strong>{t('hr.job.detail.education')}</strong>{selectedJob.min_education || '-'}</Typography>
                </CardContent>
              </Card>
              {selectedJob.responsibilities && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Typography variant="subtitle2">{t('hr.job.field.responsibilities')}</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedJob.responsibilities}</Typography>
                  </CardContent>
                </Card>
              )}
              {selectedJob.requirements && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Typography variant="subtitle2">{t('hr.job.field.requirements')}</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedJob.requirements}</Typography>
                  </CardContent>
                </Card>
              )}
              {selectedJob.benefits && (
                <Card variant="outlined">
                  <CardContent>
                    <Typography variant="subtitle2">{t('hr.job.field.benefits')}</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedJob.benefits}</Typography>
                  </CardContent>
                </Card>
              )}

              {/* Status Actions */}
              <Card variant="outlined" sx={{ mt: 2 }}>
                <CardContent>
                  <Typography variant="subtitle2" sx={{ mb: 1 }}>{t('hr.job.detail.statusActions')}</Typography>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 2 }}>
                    <Typography variant="body2">{t('hr.job.detail.currentStatus')}</Typography>
                    <Chip
                      label={jobStatusText[selectedJob.status] || selectedJob.status}
                      color={jobStatusColors[selectedJob.status] || 'default'}
                    />
                  </Box>
                  {canEditHr && validJobTransitions[selectedJob.status]?.length > 0 && (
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
    </ListPageShell>
  )
}
