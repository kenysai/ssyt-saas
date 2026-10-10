import { useState, useEffect, useMemo, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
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
  Autocomplete,
  Tooltip,
  Table,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
  Link,
  Alert,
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
  History as HistoryIcon,
  Upload as UploadIcon,
  SwapHoriz as SwapIcon,
  RemoveCircle as LeaveIcon,
  HourglassEmpty as PendingIcon,
  PlayCircleOutlined as ActiveIcon,
  CheckCircleOutlined as CompletedIcon,
  HighlightOff as CancelledIcon,
  PauseCircleOutlined as OnHoldIcon,
} from '@mui/icons-material'
import { GridColDef } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { projectApi, clientApi, type Client, type Project, type ProjectStatusLog, type ImportProjectRow, type ImportProjectResult, type ImportProjectResultRow } from '../api'
import { employeeApi } from '@/modules/employee/api'
import dayjs from 'dayjs'
import { allocationApi, type ProjectAssignment } from '@/modules/allocation/api'
import { useToast, ConfirmDialog, ImportDialog, DataTable, ListPageShell } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { apiErrorMessage } from '@/utils/password'
import { parseTableFile, cleanText } from '@/utils/importFile'
import { dateOnly, formatDate, formatDateTime } from '@/utils/date'

const projectStatusColors: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  pending: 'default',
  active: 'primary',
  completed: 'success',
  cancelled: 'error',
  on_hold: 'warning',
}

// One icon per status, so the change-status menu shows where each choice leads.
const projectStatusIcons: Record<string, React.ReactElement> = {
  pending: <PendingIcon fontSize="small" />,
  active: <ActiveIcon fontSize="small" />,
  completed: <CompletedIcon fontSize="small" />,
  cancelled: <CancelledIcon fontSize="small" />,
  on_hold: <OnHoldIcon fontSize="small" />,
}

// Define valid status transitions
const statusTransitions: Record<string, string[]> = {
  pending: ['active', 'cancelled'],
  active: ['completed', 'on_hold', 'cancelled'],
  on_hold: ['active', 'cancelled'],
  completed: [],
  cancelled: ['pending'],
}

// What the backend stores in projects.billing_type / billing_frequency (migration 000003).
const BILLING_TYPES = ['fixed_price', 'time_materials', 'monthly']
const BILLING_FREQUENCIES = ['monthly', 'quarterly', 'milestone']

interface OwnerOption {
  id: number
  name: string
  employee_no: string
}

interface ProjectFormData {
  client_id: string
  name: string
  code: string
  description: string
  owner: OwnerOption | null
  client_owner_name: string
  client_owner_phone: string
  status: string
  start_date: string
  end_date: string
  estimated_end_date: string
  billing_type: string
  billing_frequency: string
}

const emptyForm: ProjectFormData = {
  client_id: '',
  name: '',
  code: '',
  description: '',
  owner: null,
  client_owner_name: '',
  client_owner_phone: '',
  status: '',
  start_date: '',
  end_date: '',
  estimated_end_date: '',
  billing_type: '',
  billing_frequency: '',
}

interface ProjectFormFieldsProps {
  formData: ProjectFormData
  onChange: (data: ProjectFormData) => void
  clients: Client[]
  owners: OwnerOption[]
  // Edit mode: client is read-only and the status select is shown.
  editing: boolean
  statusOptions: string[]
  statusText: Record<string, string>
}

function ProjectFormFields({ formData, onChange, clients, owners, editing, statusOptions, statusText }: ProjectFormFieldsProps) {
  const { t } = useTranslation()
  const set = (patch: Partial<ProjectFormData>) => onChange({ ...formData, ...patch })
  return (
    <Box sx={{ pt: 1 }}>
      <Grid container spacing={2}>
        <Grid size={{ xs: 12, sm: editing ? 6 : 12 }}>
          <FormControl fullWidth required={!editing} disabled={editing}>
            <InputLabel>{t('project.field.client')}</InputLabel>
            <Select
              value={formData.client_id}
              label={t('project.field.client')}
              onChange={(e) => set({ client_id: e.target.value })}
            >
              {clients.map((c) => (
                <MenuItem key={c.id} value={String(c.id)}>
                  {c.name}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
        </Grid>
        {editing && (
          <Grid size={{ xs: 12, sm: 6 }}>
            <FormControl fullWidth>
              <InputLabel>{t('common.label.status')}</InputLabel>
              <Select
                value={formData.status}
                label={t('common.label.status')}
                onChange={(e) => set({ status: e.target.value })}
              >
                {statusOptions.map((st) => (
                  <MenuItem key={st} value={st}>{statusText[st] || st}</MenuItem>
                ))}
              </Select>
            </FormControl>
          </Grid>
        )}
        <Grid size={{ xs: 12 }}>
          <TextField
            label={t('project.field.projectName')}
            required
            value={formData.name}
            onChange={(e) => set({ name: e.target.value })}
            fullWidth
          />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField
            label={t('project.field.projectCode')}
            value={formData.code}
            onChange={(e) => set({ code: e.target.value })}
            fullWidth
          />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Autocomplete
            options={owners}
            value={formData.owner}
            onChange={(_, v) => set({ owner: v })}
            getOptionLabel={(o) => `${o.name} (${o.employee_no})`}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            noOptionsText={t('project.field.noOwnerOption')}
            renderInput={(params) => <TextField {...params} label={t('project.field.owner')} />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            label={t('project.field.clientOwnerName')}
            value={formData.client_owner_name}
            onChange={(e) => set({ client_owner_name: e.target.value })}
            fullWidth
            slotProps={{ htmlInput: { maxLength: 100 } }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            label={t('project.field.clientOwnerPhone')}
            value={formData.client_owner_phone}
            onChange={(e) => set({ client_owner_phone: e.target.value })}
            fullWidth
            slotProps={{ htmlInput: { maxLength: 50 } }}
          />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField
            label={t('project.field.description')}
            multiline
            rows={3}
            value={formData.description}
            onChange={(e) => set({ description: e.target.value })}
            fullWidth
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            label={t('project.field.startDate')}
            type="date"
            value={formData.start_date}
            onChange={(e) => set({ start_date: e.target.value })}
            fullWidth
            slotProps={{ inputLabel: { shrink: true } }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            label={t('project.field.endDate')}
            type="date"
            value={formData.end_date}
            onChange={(e) => set({ end_date: e.target.value })}
            fullWidth
            slotProps={{ inputLabel: { shrink: true } }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            label={t('project.field.estimatedEndDate')}
            type="date"
            value={formData.estimated_end_date}
            onChange={(e) => set({ estimated_end_date: e.target.value })}
            fullWidth
            slotProps={{ inputLabel: { shrink: true } }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }} />
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl fullWidth>
            <InputLabel>{t('project.field.billingType')}</InputLabel>
            <Select
              value={formData.billing_type}
              label={t('project.field.billingType')}
              onChange={(e) => set({ billing_type: e.target.value })}
            >
              <MenuItem value="">{t('common.option.none')}</MenuItem>
              {BILLING_TYPES.map((v) => <MenuItem key={v} value={v}>{t(`project.billingType.${v}`)}</MenuItem>)}
            </Select>
          </FormControl>
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl fullWidth>
            <InputLabel>{t('project.field.billingFrequency')}</InputLabel>
            <Select
              value={formData.billing_frequency}
              label={t('project.field.billingFrequency')}
              onChange={(e) => set({ billing_frequency: e.target.value })}
            >
              <MenuItem value="">{t('common.option.none')}</MenuItem>
              {BILLING_FREQUENCIES.map((v) => <MenuItem key={v} value={v}>{t(`project.billingFrequency.${v}`)}</MenuItem>)}
            </Select>
          </FormControl>
        </Grid>
      </Grid>
    </Box>
  )
}

export function ProjectListPage() {
  const { t } = useTranslation()

  const projectStatusText: Record<string, string> = useMemo(() => ({
    pending: t('project.status.pending'),
    active: t('project.status.active'),
    completed: t('project.status.completed'),
    cancelled: t('project.status.cancelled'),
    on_hold: t('project.status.onHold'),
  }), [t])
  const [searchName, setSearchName] = useState('')
  const [filterStatus, setFilterStatus] = useState<string>('')
  const [filterClientId, setFilterClientId] = useState<string>('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: 20 })
  const debouncedSearchName = useDebouncedValue(searchName)
  const [createModalVisible, setCreateModalVisible] = useState(false)
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [deleteConfirm, setDeleteConfirm] = useState<Project | null>(null)
  const [detailDrawerOpen, setDetailDrawerOpen] = useState(false)
  const [selectedProject, setSelectedProject] = useState<Project | null>(null)
  const [membersProject, setMembersProject] = useState<Project | null>(null)
  // Quick "leave the project" from the member table (to put right a wrong assignment)
  const [leaving, setLeaving] = useState<ProjectAssignment | null>(null)
  const [leaveDate, setLeaveDate] = useState('')
  const [leaveReason, setLeaveReason] = useState('')
  const [statusMenuAnchor, setStatusMenuAnchor] = useState<null | HTMLElement>(null)
  const [statusChangeProject, setStatusChangeProject] = useState<Project | null>(null)
  const [statusChangeDialog, setStatusChangeDialog] = useState<{ open: boolean; newStatus: string; reason: string }>({
    open: false,
    newStatus: '',
    reason: '',
  })
  const [formData, setFormData] = useState<ProjectFormData>(emptyForm)
  const toast = useToast()
  const queryClient = useQueryClient()
  const hasPermission = useAuthStore(s => s.hasPermission)
  const canCreate = hasPermission('project:create')
  const canEdit = hasPermission('project:edit')
  const canDelete = hasPermission('project:delete')
  const canEditAllocation = hasPermission('allocation:edit')

  const resetPage = () => setPaginationModel(m => ({ ...m, page: 0 }))

  const { data: projectsData, isFetching: loading, isError: listError } = useQuery({
    queryKey: ['projects', { name: debouncedSearchName, status: filterStatus, client_id: filterClientId }, paginationModel],
    queryFn: () => projectApi.list({
      name: debouncedSearchName || undefined,
      status: filterStatus || undefined,
      client_id: filterClientId ? Number(filterClientId) : undefined,
      page: paginationModel.page + 1,
      page_size: paginationModel.pageSize,
    }),
    placeholderData: keepPreviousData,
  })
  useEffect(() => {
    if (listError) toast.error(t('project.toast.loadFailed'))
  }, [listError, toast, t])
  const projects = projectsData?.success ? projectsData.data.items : []
  const total = projectsData?.success ? projectsData.data.total : 0

  // Client options for the filter / create selects. 1000 = backend page_size cap.
  const { data: clientsData } = useQuery({
    queryKey: ['clients', 'options'],
    queryFn: () => clientApi.list({ page_size: 1000 }),
  })
  const clients = clientsData?.success ? clientsData.data.items : []

  // Active employees for the internal-owner picker (same key as AllocationListPage).
  const { data: employeesData } = useQuery({
    queryKey: ['employees', 'active-all'],
    queryFn: () => employeeApi.list({ status: 'active', page_size: 1000 }),
  })
  const owners: OwnerOption[] = useMemo(() => {
    const list = employeesData?.success
      ? employeesData.data.items.map((e) => ({ id: e.id, name: e.name, employee_no: e.employee_no }))
      : []
    // Keep the current owner selectable even if inactive / not in the loaded list.
    const cur = formData.owner
    return cur && !list.some((o) => o.id === cur.id) ? [cur, ...list] : list
  }, [employeesData, formData.owner])

  const { data: statusLogsData } = useQuery({
    queryKey: ['projects', selectedProject?.id, 'statusLogs'],
    queryFn: () => projectApi.getStatusLogs(selectedProject!.id),
    enabled: detailDrawerOpen && !!selectedProject,
  })
  const statusLogs: ProjectStatusLog[] = statusLogsData?.success ? statusLogsData.data : []

  const invalidateProjects = () => queryClient.invalidateQueries({ queryKey: ['projects'] })

  // Batch import
  const [importOpen, setImportOpen] = useState(false)
  const [importRows, setImportRows] = useState<ImportProjectRow[]>([])
  const [importFileName, setImportFileName] = useState('')
  const [importResult, setImportResult] = useState<ImportProjectResult | null>(null)
  const [importLoading, setImportLoading] = useState(false)
  const [importOverwrite, setImportOverwrite] = useState(false)

  const openImport = () => {
    setImportRows([]); setImportFileName(''); setImportResult(null); setImportOverwrite(false); setImportOpen(true)
  }

  const PROJECT_FIELD_MAP: Record<keyof ImportProjectRow, string> = {
    client_name: 'client_name', name: 'name', code: 'code', description: 'description', phase: 'phase',
    owner_employee_no: 'owner_employee_no', start_date: 'start_date', end_date: 'end_date',
    estimated_end_date: 'estimated_end_date', contract_amount: 'contract_amount',
    billing_type: 'billing_type', billing_frequency: 'billing_frequency', notes: 'notes',
  }

  const handleImportFile = async (file: File) => {
    setImportFileName(file.name)
    setImportResult(null)
    try {
      const { headers, rows: rawRows } = await parseTableFile(file)
      if (!headers.length || !rawRows.length) { toast.error(t('importDialog.toast.emptyFile')); return }
      const rows: ImportProjectRow[] = rawRows
        .map((r) => {
          const row: ImportProjectRow = { client_name: '', name: '' }
          for (const key of Object.keys(PROJECT_FIELD_MAP) as (keyof ImportProjectRow)[]) {
            const idx = headers.indexOf(PROJECT_FIELD_MAP[key])
            if (idx >= 0 && r[idx]) {
              const val = cleanText(r[idx])
              if (key === 'contract_amount') (row as unknown as Record<string, unknown>)[key] = Number(val) || undefined
              else (row as unknown as Record<string, unknown>)[key] = val
            }
          }
          return row
        })
        .filter((r) => r.client_name && r.name)
      if (!rows.length) { toast.error(t('importDialog.toast.noData')); return }
      setImportRows(rows)
    } catch {
      toast.error(t('importDialog.toast.parseFailed'))
    }
  }

  const handleImportSubmit = async () => {
    if (!importRows.length) return
    setImportLoading(true)
    try {
      const res = await projectApi.import(importRows, importOverwrite)
      if (res.success && res.data) {
        setImportResult(res.data)
        invalidateProjects()
      } else {
        toast.error(t('importDialog.toast.failed'))
      }
    } catch {
      toast.error(t('importDialog.toast.requestFailed'))
    } finally {
      setImportLoading(false)
    }
  }

  const createMutation = useMutation({
    mutationFn: (data: ProjectFormData) => projectApi.create({
      client_id: Number(data.client_id),
      name: data.name,
      code: data.code || undefined,
      description: data.description || undefined,
      owner_id: data.owner?.id,
      client_owner_name: data.client_owner_name.trim() || undefined,
      client_owner_phone: data.client_owner_phone.trim() || undefined,
      start_date: data.start_date || undefined,
      end_date: data.end_date || undefined,
      estimated_end_date: data.estimated_end_date || undefined,
      billing_type: data.billing_type || undefined,
      billing_frequency: data.billing_frequency || undefined,
    }),
    onSuccess: () => {
      toast.success(t('project.toast.createSuccess'))
      setCreateModalVisible(false)
      setFormData(emptyForm)
      invalidateProjects()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.createFailed'))),
  })

  const handleCreate = () => {
    if (!formData.client_id || !formData.name) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    createMutation.mutate(formData)
  }

  const deleteMutation = useMutation({
    mutationFn: (id: number) => projectApi.delete(id),
    onSuccess: () => {
      toast.success(t('project.toast.deleteSuccess'))
      setDeleteConfirm(null)
      invalidateProjects()
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.deleteFailed'))),
  })

  const handleViewDetail = useCallback(async (project: Project) => {
    try {
      const res = await projectApi.get(project.id)
      if (res.success && res.data) {
        setSelectedProject(res.data)
        setDetailDrawerOpen(true)
      }
    } catch {
      toast.error(t('project.toast.detailFailed'))
    }
  }, [toast, t])

  const handleStatusMenuOpen = useCallback((event: React.MouseEvent<HTMLElement>, project: Project) => {
    event.stopPropagation()
    setStatusMenuAnchor(event.currentTarget)
    setStatusChangeProject(project)
  }, [])

  const handleStatusMenuClose = () => {
    setStatusMenuAnchor(null)
    setStatusChangeProject(null)
  }

  const handleStatusChange = (newStatus: string) => {
    setStatusChangeDialog({ open: true, newStatus, reason: '' })
    handleStatusMenuClose()
  }

  const statusMutation = useMutation({
    mutationFn: ({ project, status, reason }: { project: Project; status: string; reason?: string }) =>
      projectApi.changeStatus(project.id, { status, reason }),
    onSuccess: (_, { project }) => {
      toast.success(t('project.toast.statusSuccess'))
      setStatusChangeDialog({ open: false, newStatus: '', reason: '' })
      // Also refreshes the drawer's status logs (keyed under ['projects', id, ...]).
      invalidateProjects()
      if (detailDrawerOpen) {
        handleViewDetail(project)
      }
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.statusFailed'))),
  })

  const confirmStatusChange = () => {
    if (!selectedProject) return
    statusMutation.mutate({
      project: selectedProject,
      status: statusChangeDialog.newStatus,
      reason: statusChangeDialog.reason || undefined,
    })
  }

  const handleEdit = useCallback((project: Project) => {
    setSelectedProject(project)
    setFormData({
      client_id: String(project.client_id),
      name: project.name,
      code: project.code || '',
      description: project.description || '',
      owner: project.owner ? { id: project.owner.id, name: project.owner.name, employee_no: project.owner.employee_no } : null,
      client_owner_name: project.client_owner_name || '',
      client_owner_phone: project.client_owner_phone || '',
      status: project.status,
      start_date: dateOnly(project.start_date),
      end_date: dateOnly(project.end_date),
      estimated_end_date: dateOnly(project.estimated_end_date),
      billing_type: project.billing_type || '',
      billing_frequency: project.billing_frequency || '',
    })
    setEditModalVisible(true)
  }, [])

  const updateMutation = useMutation({
    // Status changes go through the dedicated endpoint (transition rules + audit log),
    // only after the regular update succeeded and only when the status was changed.
    mutationFn: async ({ project, data }: { project: Project; data: ProjectFormData }) => {
      await projectApi.update(project.id, {
        name: data.name,
        code: data.code || undefined,
        description: data.description || undefined,
        owner_id: data.owner?.id ?? 0,
        client_owner_name: data.client_owner_name.trim(),
        client_owner_phone: data.client_owner_phone.trim(),
        start_date: data.start_date || undefined,
        end_date: data.end_date || undefined,
        estimated_end_date: data.estimated_end_date || undefined,
        billing_type: data.billing_type || undefined,
        billing_frequency: data.billing_frequency || undefined,
      })
      if (data.status && data.status !== project.status) {
        try {
          await projectApi.changeStatus(project.id, { status: data.status })
        } catch (e) {
          return { statusError: e }
        }
      }
      return { statusError: undefined }
    },
    onSuccess: ({ statusError }, { project }) => {
      invalidateProjects()
      if (statusError) {
        // Fields were saved but the status was rejected: keep the dialog open on the real status.
        toast.error(apiErrorMessage(statusError, t('project.toast.statusFailed')))
        setFormData((f) => ({ ...f, status: project.status }))
        return
      }
      toast.success(t('project.toast.updateSuccess'))
      setEditModalVisible(false)
      setFormData(emptyForm)
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('project.toast.updateFailed'))),
  })

  const handleUpdate = () => {
    if (!selectedProject || !formData.name) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    updateMutation.mutate({ project: selectedProject, data: formData })
  }

  const { data: membersData, isFetching: membersLoading } = useQuery({
    queryKey: ['allocations', 'assignments', { project_id: membersProject?.id, status: 'active' }],
    queryFn: () => allocationApi.listAssignments({ project_id: membersProject!.id, status: 'active', page_size: 100 }),
    enabled: !!membersProject,
  })
  const members = membersData?.success ? membersData.data.items : []

  const leaveMutation = useMutation({
    mutationFn: ({ id, data }: { id: number; data: { leave_date: string; reason?: string } }) => allocationApi.leaveProject(id, data),
    onSuccess: () => {
      toast.success(t('allocation.toast.leaveSuccess'))
      setLeaving(null)
      queryClient.invalidateQueries({ queryKey: ['allocations'] })
      queryClient.invalidateQueries({ queryKey: ['projects'] })
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('allocation.toast.leaveFailed'))),
  })
  const openLeave = (m: ProjectAssignment) => {
    setLeaving(m)
    setLeaveDate(dayjs().format('YYYY-MM-DD'))
    setLeaveReason('')
  }

  const editStatusOptions = selectedProject ? [selectedProject.status, ...(statusTransitions[selectedProject.status] || [])] : []

  const columns: GridColDef[] = useMemo(() => [
    { field: 'code', headerName: t('project.column.code'), width: 100, valueGetter: (value) => value || '-' },
    { field: 'name', headerName: t('project.column.name'), flex: 1.5, minWidth: 140 },
    {
      field: 'client',
      headerName: t('project.column.client'),
      width: 110, valueGetter: (_, row) => row.client?.name || '-',
    },
    {
      field: 'status',
      headerName: t('common.label.status'),
      width: 110,
      renderCell: (params) => (
        <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
          <Chip
            icon={projectStatusIcons[params.value]}
            label={projectStatusText[params.value] || params.value}
            color={projectStatusColors[params.value] || 'default'}
            size="small"
          />
        </Box>
      ),
    },
    {
      field: 'owner',
      headerName: t('project.column.owner'),
      width: 100,
      valueGetter: (_, row) => row.owner?.name || '-',
    },
    {
      field: 'client_owner',
      headerName: t('project.column.clientOwner'),
      width: 120,
      valueGetter: (_, row) => row.client_owner_name || '-',
      renderCell: (params) => {
        const row = params.row as Project
        const text = row.client_owner_name || '-'
        return row.client_owner_phone
          ? <Tooltip title={row.client_owner_phone}><span>{text}</span></Tooltip>
          : <span>{text}</span>
      },
    },
    {
      field: 'member_count',
      headerName: t('project.column.members'),
      width: 70,
      align: 'center',
      headerAlign: 'center',
      renderCell: (params) => (
        <Tooltip title={t('project.members.view')}>
          <Link component="button" underline="hover" onClick={() => setMembersProject(params.row as Project)}>
            {params.value ?? 0}
          </Link>
        </Tooltip>
      ),
    },
    { field: 'start_date', headerName: t('project.column.startDate'), width: 105, valueGetter: (value) => dateOnly(value) || '-' },
    { field: 'end_date', headerName: t('project.column.endDate'), width: 105, valueGetter: (value) => dateOnly(value) || '-' },
    {
      field: 'actions',
      headerName: t('common.label.actions'),
      width: 170,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Project
        const allowedTransitions = statusTransitions[row.status] || []
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
            <IconButton size="small" onClick={() => handleViewDetail(row)} title={t('common.action.viewDetail')}>
              <VisibilityIcon fontSize="small" />
            </IconButton>
            {canEdit && (
              <IconButton size="small" onClick={() => handleEdit(row)} title={t('common.action.edit')}>
                <EditIcon fontSize="small" />
              </IconButton>
            )}
            {canEdit && allowedTransitions.length > 0 && (
              <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, row)} title={t('project.action.changeStatus')}>
                <SwapIcon fontSize="small" />
              </IconButton>
            )}
            {canDelete && (
              <IconButton size="small" color="error" onClick={() => setDeleteConfirm(row)} title={t('common.action.delete')}>
                <DeleteIcon fontSize="small" />
              </IconButton>
            )}
          </Box>
        )
      },
    },
  ], [t, projectStatusText, canEdit, canDelete, handleViewDetail, handleEdit, handleStatusMenuOpen])

  return (
    <ListPageShell
      actions={
        <>
          <Button startIcon={<RefreshIcon />} onClick={invalidateProjects}>{t('common.action.refresh')}</Button>
          {canCreate && (
            <>
              <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('project.action.import')}</Button>
              <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateModalVisible(true)}>{t('project.action.create')}</Button>
            </>
          )}
        </>
      }
      filters={
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2, alignItems: 'center' }}>
          <TextField
            placeholder={t('project.filter.searchName')}
            size="small"
            value={searchName}
            onChange={(e) => { setSearchName(e.target.value); resetPage() }}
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
            <InputLabel>{t('project.field.client')}</InputLabel>
            <Select value={filterClientId} label={t('project.field.client')} onChange={(e) => { setFilterClientId(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {clients.map((c) => (
                <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>
              ))}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 120 }}>
            <InputLabel>{t('common.label.status')}</InputLabel>
            <Select value={filterStatus} label={t('common.label.status')} onChange={(e) => { setFilterStatus(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {Object.entries(projectStatusText).map(([value, label]) => (
                <MenuItem key={value} value={value}>{label}</MenuItem>
              ))}
            </Select>
          </FormControl>
        </Box>
      }
    >
      <DataTable
        rows={projects}
        columns={columns}
        rowCount={total}
        paginationMode="server"
        paginationModel={paginationModel}
        onPaginationModelChange={setPaginationModel}
        loading={loading}
      />

      {/* Create Dialog */}
      <Dialog open={createModalVisible} onClose={() => setCreateModalVisible(false)} maxWidth="md" fullWidth>
        <DialogTitle>{t('project.dialog.create')}</DialogTitle>
        <DialogContent>
          <ProjectFormFields
            formData={formData}
            onChange={setFormData}
            clients={clients}
            owners={owners}
            editing={false}
            statusOptions={[]}
            statusText={projectStatusText}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateModalVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleCreate} disabled={createMutation.isPending}>
            {t('common.action.create')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Delete Confirm Dialog */}
      <ConfirmDialog
        open={!!deleteConfirm}
        title={t('project.dialog.delete')}
        message={t('project.dialog.confirmDelete', { name: deleteConfirm?.name })}
        onConfirm={() => deleteConfirm && deleteMutation.mutate(deleteConfirm.id)}
        onCancel={() => setDeleteConfirm(null)}
        confirmColor="error"
        confirmText={t('common.action.delete')}
        loading={deleteMutation.isPending}
      />

      {/* Edit Dialog */}
      <Dialog open={editModalVisible} onClose={() => setEditModalVisible(false)} maxWidth="md" fullWidth>
        <DialogTitle>{t('project.dialog.edit')}</DialogTitle>
        <DialogContent>
          <ProjectFormFields
            formData={formData}
            onChange={setFormData}
            clients={clients}
            owners={owners}
            editing
            statusOptions={editStatusOptions}
            statusText={projectStatusText}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditModalVisible(false)}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={handleUpdate} disabled={updateMutation.isPending}>
            {t('common.action.save')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Project members */}
      <Dialog open={!!membersProject} onClose={() => setMembersProject(null)} maxWidth="md" fullWidth>
        <DialogTitle>{t('project.members.title', { name: membersProject?.name })}</DialogTitle>
        <DialogContent>
          {!membersLoading && members.length === 0 ? (
            <Typography color="text.secondary" sx={{ py: 3, textAlign: 'center' }}>{t('project.members.empty')}</Typography>
          ) : (
            <>
              <Typography variant="body2" color="text.secondary" sx={{ mb: 1 }}>
                {t('project.members.total', { count: members.length, fte: (members.reduce((n, m) => n + m.allocation_pct, 0) / 100).toFixed(1) })}
              </Typography>
              <Table size="small">
                <TableHead>
                  <TableRow>
                    <TableCell>{t('project.members.employee')}</TableCell>
                    <TableCell>{t('project.members.employeeNo')}</TableCell>
                    <TableCell>{t('project.members.role')}</TableCell>
                    <TableCell>{t('project.members.level')}</TableCell>
                    <TableCell align="right">{t('project.members.pct')}</TableCell>
                    <TableCell>{t('project.members.joinDate')}</TableCell>
                    <TableCell>{t('project.members.plannedLeave')}</TableCell>
                    {canEditAllocation && <TableCell align="right">{t('project.members.actions')}</TableCell>}
                  </TableRow>
                </TableHead>
                <TableBody>
                  {members.map((m) => (
                    <TableRow key={m.id} hover>
                      <TableCell>{m.employee?.name ?? '-'}</TableCell>
                      <TableCell>{m.employee?.employee_no ?? '-'}</TableCell>
                      <TableCell>{m.role || '-'}</TableCell>
                      <TableCell>{m.project_level || '-'}</TableCell>
                      <TableCell align="right">{m.allocation_pct}%</TableCell>
                      <TableCell>{formatDate(m.join_date)}</TableCell>
                      <TableCell>{m.planned_leave ? formatDate(m.planned_leave) : t('project.members.openEnded')}</TableCell>
                      {canEditAllocation && (
                        <TableCell align="right">
                          <Tooltip title={t('project.members.leave')}>
                            <IconButton size="small" color="error" aria-label={`${t('project.members.leave')} ${m.employee?.name ?? ''}`} onClick={() => openLeave(m)}>
                              <LeaveIcon fontSize="small" />
                            </IconButton>
                          </Tooltip>
                        </TableCell>
                      )}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setMembersProject(null)}>{t('common.action.close')}</Button>
        </DialogActions>
      </Dialog>

      {/* Leave the project (quick action from the member table) */}
      <Dialog open={!!leaving} onClose={() => setLeaving(null)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('allocation.dialog.leaveProject')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            {leaving && (
              <Alert severity="info">
                {t('allocation.dialog.employee', { name: leaving.employee?.name })}<br />
                {t('allocation.dialog.project')}：<strong>{membersProject?.name}</strong><br />
                {t('allocation.dialog.currentAllocation', { pct: leaving.allocation_pct })}
              </Alert>
            )}
            <TextField
              label={t('allocation.dialog.leaveDate')}
              required
              type="date"
              value={leaveDate}
              onChange={(e) => setLeaveDate(e.target.value)}
              fullWidth
              slotProps={{ inputLabel: { shrink: true }, htmlInput: { min: leaving ? dateOnly(leaving.join_date) : undefined } }}
            />
            <TextField
              label={t('allocation.dialog.leaveReason')}
              multiline
              rows={2}
              value={leaveReason}
              onChange={(e) => setLeaveReason(e.target.value)}
              fullWidth
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setLeaving(null)}>{t('common.action.cancel')}</Button>
          <Button
            variant="contained"
            color="error"
            disabled={!leaveDate || leaveMutation.isPending}
            onClick={() => leaving && leaveMutation.mutate({ id: leaving.id, data: { leave_date: leaveDate, reason: leaveReason || undefined } })}
          >
            {t('allocation.dialog.confirmLeave')}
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
            <ListItemIcon sx={{ color: `${projectStatusColors[newStatus] === 'default' ? 'text' : projectStatusColors[newStatus]}.main` }}>
              {projectStatusIcons[newStatus]}
            </ListItemIcon>
            <ListItemText>{projectStatusText[newStatus]}</ListItemText>
          </MenuItem>
        ))}
      </Menu>

      {/* Status Change Dialog */}
      <Dialog open={statusChangeDialog.open} onClose={() => setStatusChangeDialog({ open: false, newStatus: '', reason: '' })}>
        <DialogTitle>{t('project.action.changeStatus')}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, minWidth: 300 }}>
            <Typography sx={{ mb: 2 }}>
              {t('project.dialog.changeStatusTo')}<Chip label={projectStatusText[statusChangeDialog.newStatus]} color={projectStatusColors[statusChangeDialog.newStatus]} size="small" sx={{ ml: 1 }} />
            </Typography>
            <TextField
              label={t('project.field.reason')}
              multiline
              rows={3}
              value={statusChangeDialog.reason}
              onChange={(e) => setStatusChangeDialog({ ...statusChangeDialog, reason: e.target.value })}
              fullWidth
              placeholder={t('project.dialog.reasonPlaceholder')}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setStatusChangeDialog({ open: false, newStatus: '', reason: '' })}>{t('common.action.cancel')}</Button>
          <Button variant="contained" onClick={confirmStatusChange} disabled={statusMutation.isPending}>
            {t('common.action.confirm')}
          </Button>
        </DialogActions>
      </Dialog>

      {/* Detail Drawer */}
      <Drawer open={detailDrawerOpen} onClose={() => setDetailDrawerOpen(false)} anchor="right">
        <Box sx={{ width: 450, p: 2 }}>
          {selectedProject && (
            <>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
                <Typography variant="h6">{t('project.detail.title', { name: selectedProject.name })}</Typography>
                <Box>
                  {canEdit && (
                    <IconButton size="small" onClick={() => handleEdit(selectedProject)} title={t('common.action.edit')}>
                      <EditIcon fontSize="small" />
                    </IconButton>
                  )}
                  {canEdit && statusTransitions[selectedProject.status]?.length > 0 && (
                    <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, selectedProject)} title={t('project.action.changeStatus')}>
                      <SwapIcon fontSize="small" />
                    </IconButton>
                  )}
                </Box>
              </Box>
              <Card variant="outlined" sx={{ mb: 2 }}>
                <CardContent>
                  <Typography><strong>{t('project.detail.code')}</strong>{selectedProject.code || '-'}</Typography>
                  <Typography><strong>{t('project.detail.client')}</strong>{selectedProject.client?.name || '-'}</Typography>
                  <Typography>
                    <strong>{t('project.detail.status')}</strong>
                    <Chip
                      label={projectStatusText[selectedProject.status] || selectedProject.status}
                      color={projectStatusColors[selectedProject.status] || 'default'}
                      size="small"
                      sx={{ ml: 1 }}
                    />
                  </Typography>
                  <Typography><strong>{t('project.detail.owner')}</strong>{selectedProject.owner?.name || '-'}</Typography>
                  <Typography>
                    <strong>{t('project.detail.clientOwner')}</strong>
                    {selectedProject.client_owner_name || '-'}
                    {selectedProject.client_owner_phone ? ` (${selectedProject.client_owner_phone})` : ''}
                  </Typography>
                  <Typography><strong>{t('project.detail.phase')}</strong>{selectedProject.phase || '-'}</Typography>
                  <Typography><strong>{t('project.detail.startDate')}</strong>{dateOnly(selectedProject.start_date) || '-'}</Typography>
                  <Typography><strong>{t('project.detail.endDate')}</strong>{dateOnly(selectedProject.end_date) || '-'}</Typography>
                  <Typography><strong>{t('project.detail.estEndDate')}</strong>{dateOnly(selectedProject.estimated_end_date) || '-'}</Typography>
                  {selectedProject.contract_amount != null && (
                    <Typography><strong>{t('project.detail.contractAmount')}</strong>{selectedProject.contract_amount}</Typography>
                  )}
                  <Typography><strong>{t('project.detail.billingType')}</strong>{selectedProject.billing_type ? t(`project.billingType.${selectedProject.billing_type}`, { defaultValue: selectedProject.billing_type }) : '-'}</Typography>
                  <Typography><strong>{t('project.detail.billingFreq')}</strong>{selectedProject.billing_frequency ? t(`project.billingFrequency.${selectedProject.billing_frequency}`, { defaultValue: selectedProject.billing_frequency }) : '-'}</Typography>
                </CardContent>
              </Card>
              {selectedProject.description && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Typography variant="subtitle2">{t('project.detail.descriptionSection')}</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedProject.description}</Typography>
                  </CardContent>
                </Card>
              )}
              {selectedProject.notes && (
                <Card variant="outlined" sx={{ mb: 2 }}>
                  <CardContent>
                    <Typography variant="subtitle2">{t('project.detail.notes')}</Typography>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedProject.notes}</Typography>
                  </CardContent>
                </Card>
              )}
              {/* Status History Timeline */}
              <Card variant="outlined">
                <CardContent>
                  <Box sx={{ display: 'flex', alignItems: 'center', mb: 2 }}>
                    <HistoryIcon sx={{ mr: 1 }} fontSize="small" />
                    <Typography variant="subtitle2">{t('project.detail.statusHistory')}</Typography>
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
                                label={log.old_status ? (projectStatusText[log.old_status] || log.old_status) : t('project.detail.initialStatus')}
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
                                  {t('project.detail.reason', { reason: log.reason })}
                                </Typography>
                              </Box>
                            )}
                            <Box sx={{ display: 'block' }}>
                              <Typography variant="caption" color="text.secondary">
                                {formatDateTime(log.changed_at)} {log.changed_by && `by ${log.changed_by}`}
                              </Typography>
                            </Box>
                          </TimelineContent>
                        </TimelineItem>
                      ))}
                    </Timeline>
                  ) : (
                    <Typography variant="body2" color="text.secondary">
                      {t('project.detail.noStatusHistory')}
                    </Typography>
                  )}
                </CardContent>
              </Card>
            </>
          )}
        </Box>
      </Drawer>

      <ImportDialog<ImportProjectRow, ImportProjectResultRow>
        open={importOpen}
        onClose={() => setImportOpen(false)}
        title={t('project.import.title')}
        hint={t('project.import.hint')}
        fileName={importFileName}
        onSelectFile={handleImportFile}
        rows={importRows}
        previewColumns={[
          { header: t('project.client.column.name'), render: (row) => row.client_name },
          { header: t('project.column.name'), render: (row) => row.name },
          { header: t('project.column.code'), render: (row) => row.code || '-' },
        ]}
        overwrite={importOverwrite}
        onOverwriteChange={setImportOverwrite}
        overwriteLabel={t('importDialog.overwrite')}
        result={importResult}
        resultColumns={[
          { header: t('project.column.name'), render: (r) => r.name },
          { header: t('project.column.code'), render: (r) => r.code || '-' },
        ]}
        loading={importLoading}
        onSubmit={handleImportSubmit}
        sampleFileName="projects_sample.xlsx"
        sampleColumns={[
          { key: 'client_name', zh: '客户名称', en: 'Client Name' },
          { key: 'name', zh: '项目名称', en: 'Project Name' },
          { key: 'code', zh: '项目编码', en: 'Project Code' },
          { key: 'description', zh: '描述', en: 'Description' },
          { key: 'phase', zh: '阶段', en: 'Phase' },
          { key: 'owner_employee_no', zh: '负责人工号', en: 'Owner Employee No' },
          { key: 'start_date', zh: '开始日期', en: 'Start Date' },
          { key: 'end_date', zh: '结束日期', en: 'End Date' },
          { key: 'estimated_end_date', zh: '预计结束日期', en: 'Estimated End Date' },
          { key: 'contract_amount', zh: '合同金额', en: 'Contract Amount' },
          { key: 'billing_type', zh: '结算方式', en: 'Billing Type' },
          { key: 'billing_frequency', zh: '结算频率', en: 'Billing Frequency' },
          { key: 'notes', zh: '备注', en: 'Notes' },
        ]}
        sampleExampleRow={['示例客户有限公司', '示例项目', 'PRJ001', '', 'in_progress', 'E0001', '2026-01-01', '', '2026-12-31', '100000', '', '', '']}
      />
    </ListPageShell>
  )
}
