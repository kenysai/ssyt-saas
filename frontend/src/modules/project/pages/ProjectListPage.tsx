import { Fragment, useState, useEffect, useMemo, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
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
  TableContainer,
  Tabs,
  Tab,
  Link,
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
  Edit as EditIcon,
  Upload as UploadIcon,
  Download as DownloadIcon,
  SwapHoriz as SwapIcon,
  RemoveCircle as LeaveIcon,
  ReceiptLong as InvoiceIcon,
  Link as LinkIcon,
  PersonSearch as MatchIcon,
  WorkOutlined as RecruitIcon,
} from '@mui/icons-material'
import { GridColDef, type GridSortModel } from '@mui/x-data-grid'
import { useQuery, useMutation, useQueryClient, keepPreviousData } from '@tanstack/react-query'
import { projectApi, clientApi, type Client, type Project, type ProjectStatusLog, type ImportProjectRow, type ImportProjectResult, type ImportProjectResultRow, type InvoicePartyOption, type ProjectOption } from '../api'
import { employeeApi } from '@/modules/employee/api'
import { departmentApi, type Department } from '@/modules/organization/api'
import { allocationApi, type ProjectAssignment } from '@/modules/allocation/api'
import { invoiceApi, type Invoice } from '@/modules/invoice/api'
import { RemoveAssignmentDialog } from '@/modules/allocation/components/RemoveAssignmentDialog'
import { JoinProjectDialog } from '@/modules/allocation/components/JoinProjectDialog'
import { AssignmentProfileDialog } from '@/modules/allocation/components/AssignmentProfileDialog'
import { useToast, ConfirmDialog, ImportDialog, DataTable, ListPageShell, DetailDrawer, DetailSection, DetailField, DEFAULT_PAGE_SIZE } from '@/components'
import { useAuthStore } from '@/store/authStore'
import { useDebouncedValue } from '@/hooks/useDebouncedValue'
import { apiErrorMessage } from '@/utils/apiError'
import { parseTableFile, cleanText, exportToExcel } from '@/utils/importFile'
import { dateOnly, formatDate, formatDateTime } from '@/utils/date'
import { sortParams } from '@/utils/tableSort'

// The team tab lists every stint, so each group of the table carries the name of its status.
const MEMBER_STATUSES = ['active', 'planned', 'suspended', 'left'] as const

const MEMBER_GROUP_LABEL: Record<(typeof MEMBER_STATUSES)[number], string> = {
  active: 'project.members.groupActive',
  planned: 'project.members.groupPlanned',
  suspended: 'project.members.groupSuspended',
  left: 'project.members.groupLeft',
}

const projectStatusColors: Record<string, 'default' | 'primary' | 'secondary' | 'error' | 'warning' | 'info' | 'success'> = {
  pending: 'default',
  active: 'primary',
  completed: 'success',
  cancelled: 'error',
  on_hold: 'warning',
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
  department_ids?: number[]
}

interface ProjectFormData {
  client_id: string
  name: string
  code: string
  description: string
  owner: OwnerOption | null
  project_manager: OwnerOption | null
  bu_id: string
  bu_manually_set?: boolean
  client_owner_name: string
  client_owner_phone: string
  status: string
  start_date: string
  end_date: string
  estimated_end_date: string
  billing_type: string
  billing_frequency: string
  // The entity invoices for this project are made out to; `invoice_party_new` is set instead while a new one is typed.
  invoice_party: InvoicePartyOption | null
  invoice_party_new: { name: string; address: string } | null
}

// The picker entry that starts a new entity instead of picking a saved one.
const NEW_PARTY_ID = -1

const emptyForm: ProjectFormData = {
  client_id: '',
  name: '',
  code: '',
  description: '',
  owner: null,
  project_manager: null,
  bu_id: '',
  bu_manually_set: false,
  client_owner_name: '',
  client_owner_phone: '',
  status: '',
  start_date: '',
  end_date: '',
  estimated_end_date: '',
  billing_type: '',
  billing_frequency: '',
  invoice_party: null,
  invoice_party_new: null,
}

interface ProjectFormFieldsProps {
  formData: ProjectFormData
  onChange: (data: ProjectFormData) => void
  clients: Client[]
  owners: OwnerOption[]
  buOptions: Department[]
  deptToBuMap: Map<number, Department>
  // Edit mode: client is read-only and the status select is shown.
  editing: boolean
  statusOptions: string[]
  statusText: Record<string, string>
}

function resolveEmployeeBUs(person: OwnerOption | null, deptToBuMap: Map<number, Department>): Department[] {
  if (!person?.department_ids?.length) return []
  const seen = new Set<number>()
  const out: Department[] = []
  for (const deptId of person.department_ids) {
    const bu = deptToBuMap.get(deptId)
    if (bu && !seen.has(bu.id)) {
      seen.add(bu.id)
      out.push(bu)
    }
  }
  return out
}

function inferBestBuId(
  owner: OwnerOption | null,
  pm: OwnerOption | null,
  deptToBuMap: Map<number, Department>,
): string {
  const ownerBUs = resolveEmployeeBUs(owner, deptToBuMap)
  const pmBUs = resolveEmployeeBUs(pm, deptToBuMap)
  if (ownerBUs.length === 1) return String(ownerBUs[0].id)
  if (ownerBUs.length > 1) {
    const overlap = ownerBUs.find((obu) => pmBUs.some((pbu) => pbu.id === obu.id))
    return String((overlap ?? ownerBUs[0]).id)
  }
  if (pmBUs.length >= 1) return String(pmBUs[0].id)
  return ''
}

function ProjectFormFields({ formData, onChange, clients, owners, buOptions, deptToBuMap, editing, statusOptions, statusText }: ProjectFormFieldsProps) {
  const { t } = useTranslation()
  const set = (patch: Partial<ProjectFormData>) => onChange({ ...formData, ...patch })
  const ownerBUs = useMemo(() => resolveEmployeeBUs(formData.owner, deptToBuMap), [formData.owner, deptToBuMap])
  // The entities already invoiced to somewhere the caller can see. The list ends with the entry that starts a new one.
  const { data: partyOptionsData } = useQuery({
    queryKey: ['projects', 'invoice-parties'],
    queryFn: () => projectApi.invoiceParties({ limit: 500 }),
  })
  const newPartyOption = useMemo<InvoicePartyOption>(
    () => ({ id: NEW_PARTY_ID, name: t('project.field.invoicePartyNew'), address: '', note: '', use_count: 0 }),
    [t],
  )
  const partyOptions = useMemo(() => {
    const list = partyOptionsData?.success ? partyOptionsData.data : []
    // Keep the current entity selectable even when it is not in the list (e.g. it is no longer used by any project).
    const current = formData.invoice_party
    const withCurrent = current && !list.some((p) => p.id === current.id) ? [current, ...list] : list
    return [...withCurrent, newPartyOption]
  }, [partyOptionsData, formData.invoice_party, newPartyOption])
  return (
    <Box sx={{ pt: 0.5 }}>
      <Grid container spacing={1.5}>
        <Grid size={{ xs: 12 }}>
          <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5 }}>
            {t('project.detail.basicSection')}
          </Typography>
        </Grid>
        <Grid size={{ xs: 12, sm: 8 }}>
          <TextField
            size="small"
            label={t('project.field.projectName')}
            required
            value={formData.name}
            onChange={(e) => set({ name: e.target.value })}
            fullWidth
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 4 }}>
          <TextField
            size="small"
            label={t('project.field.projectCode')}
            value={formData.code}
            onChange={(e) => set({ code: e.target.value })}
            fullWidth
          />
        </Grid>
        <Grid size={{ xs: 12, sm: editing ? 4 : 6 }}>
          <FormControl size="small" fullWidth required={!editing} disabled={editing}>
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
        <Grid size={{ xs: 12, sm: editing ? 4 : 6 }}>
          <Autocomplete
            size="small"
            options={owners}
            value={formData.owner}
            onChange={(_, v) => {
              const patch: Partial<ProjectFormData> = { owner: v }
              if (!formData.bu_manually_set) {
                patch.bu_id = inferBestBuId(v, formData.project_manager, deptToBuMap)
              }
              set(patch)
            }}
            getOptionLabel={(o) => `${o.name} (${o.employee_no})`}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            noOptionsText={t('project.field.noOwnerOption')}
            renderInput={(params) => <TextField {...params} size="small" label={t('project.field.owner')} />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: editing ? 4 : 6 }}>
          <Autocomplete
            size="small"
            options={owners}
            value={formData.project_manager}
            onChange={(_, v) => {
              const patch: Partial<ProjectFormData> = { project_manager: v }
              if (!formData.bu_manually_set) {
                patch.bu_id = inferBestBuId(formData.owner, v, deptToBuMap)
              }
              set(patch)
            }}
            getOptionLabel={(o) => `${o.name} (${o.employee_no})`}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            noOptionsText={t('project.field.noOwnerOption')}
            renderInput={(params) => <TextField {...params} size="small" label={t('project.field.projectManager')} />}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: editing ? 4 : 6 }}>
          <FormControl size="small" fullWidth>
            <InputLabel>{t('project.field.bu')}</InputLabel>
            <Select
              value={formData.bu_id}
              label={t('project.field.bu')}
              onChange={(e) => set({ bu_id: e.target.value, bu_manually_set: true })}
            >
              {buOptions.map((bu) => (
                <MenuItem key={bu.id} value={String(bu.id)}>{bu.name}</MenuItem>
              ))}
            </Select>
          </FormControl>
          {ownerBUs.length > 1 && (
            <Box sx={{ display: 'flex', alignItems: 'center', flexWrap: 'wrap', gap: 0.5, mt: 0.5 }}>
              <Typography variant="caption" color="warning.main">
                {t('project.field.multiBuHint')}
              </Typography>
              {ownerBUs.map((bu) => {
                const selected = formData.bu_id === String(bu.id)
                return (
                  <Chip
                    key={bu.id}
                    size="small"
                    label={bu.name}
                    color={selected ? 'primary' : 'default'}
                    variant={selected ? 'filled' : 'outlined'}
                    onClick={() => set({ bu_id: String(bu.id), bu_manually_set: true })}
                    sx={{ height: 20, fontSize: '0.7rem' }}
                  />
                )
              })}
            </Box>
          )}
        </Grid>
        {editing && (
          <Grid size={{ xs: 12, sm: 4 }}>
            <FormControl size="small" fullWidth>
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
        <Grid size={{ xs: 12, sm: 4 }}>
          <TextField
            size="small"
            label={t('project.field.clientOwnerName')}
            value={formData.client_owner_name}
            onChange={(e) => set({ client_owner_name: e.target.value })}
            fullWidth
            slotProps={{ htmlInput: { maxLength: 100 } }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 4 }}>
          <TextField
            size="small"
            label={t('project.field.clientOwnerPhone')}
            value={formData.client_owner_phone}
            onChange={(e) => set({ client_owner_phone: e.target.value })}
            fullWidth
            slotProps={{ htmlInput: { maxLength: 50 } }}
          />
        </Grid>

        <Grid size={{ xs: 12 }}>
          <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: 0.5 }}>
            {t('project.detail.scheduleSection')}
          </Typography>
        </Grid>
        <Grid size={{ xs: 12, sm: 4 }}>
          <TextField
            size="small"
            label={t('project.field.startDate')}
            type="date"
            value={formData.start_date}
            onChange={(e) => set({ start_date: e.target.value })}
            fullWidth
            slotProps={{ inputLabel: { shrink: true } }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 4 }}>
          <TextField
            size="small"
            label={t('project.field.estimatedEndDate')}
            type="date"
            value={formData.estimated_end_date}
            onChange={(e) => set({ estimated_end_date: e.target.value })}
            fullWidth
            slotProps={{ inputLabel: { shrink: true } }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 4 }}>
          <TextField
            size="small"
            label={t('project.field.endDate')}
            type="date"
            value={formData.end_date}
            onChange={(e) => set({ end_date: e.target.value })}
            fullWidth
            slotProps={{ inputLabel: { shrink: true } }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <FormControl size="small" fullWidth>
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
          <FormControl size="small" fullWidth>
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
        <Grid size={{ xs: 12 }}>
          <Typography variant="subtitle2" color="text.secondary" sx={{ borderBottom: 1, borderColor: 'divider', pb: 0.5, mt: 0.5 }}>
            {t('project.field.invoiceSection')}
          </Typography>
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <Autocomplete
            size="small"
            options={partyOptions}
            value={formData.invoice_party_new ? newPartyOption : formData.invoice_party}
            onChange={(_, v) => {
              if (!v) set({ invoice_party: null, invoice_party_new: null })
              else if (v.id === NEW_PARTY_ID) set({ invoice_party: null, invoice_party_new: { name: '', address: '' } })
              else set({ invoice_party: v, invoice_party_new: null })
            }}
            getOptionLabel={(o) => o.name}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            noOptionsText={t('project.field.invoicePartyNoOption')}
            renderOption={(props, p) => {
              const { key, ...rest } = props
              return (
                <li key={key} {...rest}>
                  <Box sx={{ minWidth: 0 }}>
                    <Typography variant="body2" noWrap>
                      {p.name}{p.note ? ` · ${p.note}` : ''}
                    </Typography>
                    {p.address && (
                      <Typography variant="caption" color="text.secondary" noWrap component="div">
                        {p.address.split('\n')[0]}
                      </Typography>
                    )}
                  </Box>
                </li>
              )
            }}
            renderInput={(params) => (
              <TextField {...params} size="small" label={t('project.field.invoiceParty')} placeholder={t('project.field.invoicePartyPlaceholder')} />
            )}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }} sx={{ display: 'flex', alignItems: 'center' }}>
          <Typography variant="caption" color="text.secondary">
            {formData.invoice_party_new ? t('project.field.invoicePartyNewHint') : t('project.field.invoicePartyHint')}
          </Typography>
        </Grid>
        {formData.invoice_party_new && (
          <>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                size="small"
                label={t('project.field.invoicePartyName')}
                required
                value={formData.invoice_party_new.name}
                onChange={(e) => set({ invoice_party_new: { ...formData.invoice_party_new!, name: e.target.value } })}
                fullWidth
                slotProps={{ htmlInput: { maxLength: 255 } }}
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                size="small"
                label={t('project.field.invoicePartyAddress')}
                value={formData.invoice_party_new.address}
                onChange={(e) => set({ invoice_party_new: { ...formData.invoice_party_new!, address: e.target.value } })}
                fullWidth
                slotProps={{ htmlInput: { maxLength: 2000 } }}
              />
            </Grid>
          </>
        )}
        <Grid size={{ xs: 12 }}>
          <TextField
            size="small"
            label={t('project.field.description')}
            multiline
            rows={2}
            value={formData.description}
            onChange={(e) => set({ description: e.target.value })}
            fullWidth
          />
        </Grid>
      </Grid>
    </Box>
  )
}

export function ProjectListPage() {
  const { t } = useTranslation()
  // The detail labels carry their own trailing colon; the drawer lays labels out itself.
  const detailLabel = (key: string) => t(`project.detail.${key}`).replace(/[：:]\s*$/, '')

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
  const [filterBuId, setFilterBuId] = useState<string>('')
  const [paginationModel, setPaginationModel] = useState({ page: 0, pageSize: DEFAULT_PAGE_SIZE })
  const [sortModel, setSortModel] = useState<GridSortModel>([])
  const debouncedSearchName = useDebouncedValue(searchName)
  const [createModalVisible, setCreateModalVisible] = useState(false)
  const [editModalVisible, setEditModalVisible] = useState(false)
  const [deleteConfirm, setDeleteConfirm] = useState<Project | null>(null)
  const [detailDrawerOpen, setDetailDrawerOpen] = useState(false)
  const [selectedProject, setSelectedProject] = useState<Project | null>(null)
  const [detailTab, setDetailTab] = useState<'overview' | 'team'>('overview')
  const [memberSearch, setMemberSearch] = useState('')
  // The member being taken off the project (to put right a wrong assignment)
  const [removing, setRemoving] = useState<ProjectAssignment | null>(null)
  const [editingMember, setEditingMember] = useState<{ assignment: ProjectAssignment; tab: 0 | 1 } | null>(null)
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
  const navigate = useNavigate()
  const hasPermission = useAuthStore(s => s.hasPermission)
  const hasMenu = useAuthStore(s => s.hasMenu)
  const canCreate = hasPermission('project:create')
  const canEdit = hasPermission('project:edit')
  const canDelete = hasPermission('project:delete')
  const canAllocate = hasPermission('allocation:edit')
  const canInvoice = hasMenu('menu:tools')
  // Filing an existing invoice under the project is the same bookkeeping edit the invoicing tool offers.
  const canLinkInvoices = canEdit || hasPermission('invoice:create')
  const canRecruit = hasMenu('menu:hr')
  // Taking someone off a project: "it ended" needs allocation:edit, "assigned by mistake" allocation:withdraw
  const canRemoveMember = hasPermission('allocation:edit') || hasPermission('allocation:withdraw')
  const [matchDialogOpen, setMatchDialogOpen] = useState(false)
  // Attaching invoices that were issued before the project link existed (or without one).
  const [linkDialogOpen, setLinkDialogOpen] = useState(false)
  const [linkKeyword, setLinkKeyword] = useState('')
  const [linkPicked, setLinkPicked] = useState<Invoice[]>([])
  const [matchTechFilter, setMatchTechFilter] = useState('')
  const currentMonth = useMemo(() => new Date().toISOString().slice(0, 7), [])

  const resetPage = () => setPaginationModel(m => ({ ...m, page: 0 }))

  const { data: projectsData, isFetching: loading, isError: listError } = useQuery({
    queryKey: ['projects', { name: debouncedSearchName, status: filterStatus, client_id: filterClientId, bu_id: filterBuId }, paginationModel, sortModel],
    queryFn: () => projectApi.list({
      name: debouncedSearchName || undefined,
      ...sortParams(sortModel),
      status: filterStatus || undefined,
      client_id: filterClientId ? Number(filterClientId) : undefined,
      bu_id: filterBuId ? Number(filterBuId) : undefined,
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

  // Top-level departments (Business Units) for the BU filter select.
  const { data: deptTreeData } = useQuery({
    queryKey: ['departments', 'tree'],
    queryFn: () => departmentApi.tree(),
  })
  const buOptions = useMemo(
    () => (deptTreeData?.success ? deptTreeData.data.departments : []),
    [deptTreeData],
  )
  // Map every department id in the tree to its top-level BU so multi-BU owners can be detected client-side.
  const deptToBuMap = useMemo(() => {
    const map = new Map<number, Department>()
    const walk = (nodes: Department[], rootBu: Department) => {
      for (const n of nodes) {
        map.set(n.id, rootBu)
        if (n.children?.length) walk(n.children, rootBu)
      }
    }
    for (const bu of buOptions) {
      map.set(bu.id, bu)
      if (bu.children?.length) walk(bu.children, bu)
    }
    return map
  }, [buOptions])

  // Active employees for the internal-owner picker (same key as AllocationListPage). Only a picker's worth of
  // each person is loaded, so this works without the right to read employee records.
  const { data: employeesData } = useQuery({
    queryKey: ['employees', 'options', 'active'],
    queryFn: () => employeeApi.options({ status: 'active', limit: 1000 }),
  })
  const owners: OwnerOption[] = useMemo(() => {
    const list = employeesData?.success
      ? employeesData.data.map((e) => ({ id: e.id, name: e.name, employee_no: e.employee_no, department_ids: e.department_ids }))
      : []
    // Keep the current owner / project manager selectable even if inactive / not in the loaded list.
    const extras: OwnerOption[] = []
    for (const cur of [formData.owner, formData.project_manager]) {
      if (cur && !list.some((o) => o.id === cur.id) && !extras.some((o) => o.id === cur.id)) {
        extras.push(cur)
      }
    }
    return extras.length ? [...extras, ...list] : list
  }, [employeesData, formData.owner, formData.project_manager])

  const { data: statusLogsData } = useQuery({
    queryKey: ['projects', selectedProject?.id, 'statusLogs'],
    queryFn: () => projectApi.getStatusLogs(selectedProject!.id),
    enabled: detailDrawerOpen && !!selectedProject,
  })
  const statusLogs: ProjectStatusLog[] = statusLogsData?.success ? statusLogsData.data : []

  // The invoices issued for this project (not the client's other projects: each is invoiced on its own).
  const { data: projectInvoicesData } = useQuery({
    queryKey: ['invoices', 'by-project', selectedProject?.id],
    queryFn: () => invoiceApi.list({ project_id: selectedProject!.id, page: 1, page_size: 10 }),
    enabled: detailDrawerOpen && !!selectedProject && canInvoice,
  })
  const projectInvoices = projectInvoicesData?.success ? projectInvoicesData.data.items : []

  const debouncedLinkKeyword = useDebouncedValue(linkKeyword)
  const { data: linkCandidatesData, isFetching: linkCandidatesFetching } = useQuery({
    queryKey: ['invoices', 'link-candidates', debouncedLinkKeyword],
    queryFn: () => invoiceApi.list({ keyword: debouncedLinkKeyword || undefined, page: 1, page_size: 50 }),
    enabled: linkDialogOpen,
  })
  // What can still be attached: everything the search finds that this project does not already list, the ones no
  // project has claimed yet first (they are the ones usually looked for here).
  const linkCandidates = useMemo(() => {
    const items = linkCandidatesData?.success ? linkCandidatesData.data.items : []
    return items
      .filter((inv) => inv.project_id !== selectedProject?.id)
      .sort((a, b) => Number(a.project_id !== null) - Number(b.project_id !== null))
  }, [linkCandidatesData, selectedProject?.id])
  const linkCandidateTotal = linkCandidatesData?.success ? linkCandidatesData.data.total : 0

  const linkInvoicesMutation = useMutation({
    mutationFn: (ids: number[]) => Promise.all(ids.map((id) => invoiceApi.setProject(id, selectedProject!.id))),
    onSuccess: (done) => {
      toast.success(t('projectLink.linkInvoicesDone', { count: done.length }))
      queryClient.invalidateQueries({ queryKey: ['invoices'] })
      setLinkDialogOpen(false)
      setLinkPicked([])
    },
    onError: (e: unknown) => toast.error(apiErrorMessage(e, t('projectLink.linkInvoicesFailed'))),
  })

  const openLinkDialog = () => {
    // Open on the unfiled invoices themselves: a keyword taken from the project would hide the list before it is read.
    setLinkKeyword('')
    setLinkPicked([])
    setLinkDialogOpen(true)
  }

  const { data: monthlyAllocData } = useQuery({
    queryKey: ['allocations', 'monthly', currentMonth, 'match'],
    queryFn: () => allocationApi.getMonthlyAllocations(currentMonth),
    enabled: matchDialogOpen,
  })
  const { data: activeEmpsListData } = useQuery({
    queryKey: ['employees', 'active-full', 'match'],
    queryFn: () => employeeApi.list({ employment: 'current', page: 1, page_size: 200 }),
    enabled: matchDialogOpen,
  })

  const availablePool = useMemo(() => {
    const allocMap = new Map<number, number>()
    if (monthlyAllocData?.success) {
      for (const row of monthlyAllocData.data) {
        allocMap.set(row.employee_id, row.total_pct)
      }
    }
    const emps = activeEmpsListData?.success ? activeEmpsListData.data.items : []
    const q = matchTechFilter.trim().toLowerCase()
    return emps
      .map((e) => {
        const usedPct = allocMap.get(e.id) ?? 0
        return { emp: e, usedPct, availPct: Math.max(0, 100 - usedPct) }
      })
      .filter((x) => x.availPct > 0)
      .filter((x) => {
        if (!q) return true
        const stackStr = (x.emp.tech_stack ?? []).join(' ').toLowerCase()
        const posStr = (x.emp.position ?? '').toLowerCase()
        const nameStr = x.emp.name.toLowerCase()
        return stackStr.includes(q) || posStr.includes(q) || nameStr.includes(q)
      })
      .sort((a, b) => b.availPct - a.availPct)
  }, [monthlyAllocData, activeEmpsListData, matchTechFilter])

  // Quick assign opens the join dialog on this project: someone already on another project has to split their time.
  const [joining, setJoining] = useState<{ id: number; name: string } | null>(null)
  const matchProject = selectedProject
  const joiningProject = useMemo<ProjectOption | undefined>(
    () => (matchProject ? { id: matchProject.id, name: matchProject.name, code: matchProject.code, status: matchProject.status, client_id: matchProject.client_id, client_name: matchProject.client?.name ?? '' } : undefined),
    [matchProject],
  )

  const invalidateProjects = () => queryClient.invalidateQueries({ queryKey: ['projects'] })
  const [exporting, setExporting] = useState(false)

  const handleExport = async () => {
    setExporting(true)
    try {
      const res = await projectApi.list({
        name: debouncedSearchName || undefined,
        status: filterStatus || undefined,
        client_id: filterClientId ? Number(filterClientId) : undefined,
        bu_id: filterBuId ? Number(filterBuId) : undefined,
        page: 1,
        page_size: 1000,
      })
      const list = res.success ? res.data.items : []
      await exportToExcel(
        `projects_${new Date().toISOString().slice(0, 10)}.xlsx`,
        [
          { header: t('project.column.code'), value: (r) => r.code || '' },
          { header: t('project.column.name'), value: (r) => r.name },
          { header: t('project.column.client'), value: (r) => r.client?.name || '' },
          { header: t('project.column.bu'), value: (r) => r.bu?.name || '' },
          { header: t('common.label.status'), value: (r) => projectStatusText[r.status] || r.status },
          { header: t('project.column.owner'), value: (r) => r.owner?.name || '' },
          { header: t('project.column.projectManager'), value: (r) => r.project_manager?.name || '' },
          { header: t('project.column.clientOwner'), value: (r) => r.client_owner_name || '' },
          { header: t('project.field.clientOwnerPhone'), value: (r) => r.client_owner_phone || '' },
          { header: t('project.column.members'), value: (r) => r.member_count ?? 0 },
          { header: t('project.column.startDate'), value: (r) => dateOnly(r.start_date) || '' },
          { header: t('project.column.endDate'), value: (r) => dateOnly(r.end_date) || '' },
          { header: t('project.field.billingType'), value: (r) => r.billing_type ? t(`project.billingType.${r.billing_type}`, { defaultValue: r.billing_type }) : '' },
          { header: t('project.field.billingFrequency'), value: (r) => r.billing_frequency ? t(`project.billingFrequency.${r.billing_frequency}`, { defaultValue: r.billing_frequency }) : '' },
        ],
        list,
      )
    } catch (e) {
      toast.error(apiErrorMessage(e, t('common.toast.actionFailed')))
    } finally {
      setExporting(false)
    }
  }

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
    owner_employee_no: 'owner_employee_no', project_manager_employee_no: 'project_manager_employee_no',
    bu_name: 'bu_name',
    client_owner_name: 'client_owner_name', client_owner_phone: 'client_owner_phone',
    start_date: 'start_date', end_date: 'end_date',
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
    } catch (e) {
      toast.error(apiErrorMessage(e, t('importDialog.toast.requestFailed')))
    } finally {
      setImportLoading(false)
    }
  }

  // A new entity typed in the form is created along with the project; otherwise the picked one is referenced.
  const partyPayload = (data: ProjectFormData) => {
    const created = data.invoice_party_new
    if (created?.name.trim()) {
      return { invoice_party: { name: created.name.trim(), address: created.address.trim(), note: '' } }
    }
    return { invoice_party_id: data.invoice_party?.id ?? 0 }
  }

  const createMutation = useMutation({
    mutationFn: (data: ProjectFormData) => projectApi.create({
      client_id: Number(data.client_id),
      name: data.name,
      code: data.code || undefined,
      description: data.description || undefined,
      owner_id: data.owner?.id,
      project_manager_id: data.project_manager?.id,
      bu_id: data.bu_id ? Number(data.bu_id) : undefined,
      client_owner_name: data.client_owner_name.trim() || undefined,
      client_owner_phone: data.client_owner_phone.trim() || undefined,
      start_date: data.start_date || undefined,
      end_date: data.end_date || undefined,
      estimated_end_date: data.estimated_end_date || undefined,
      billing_type: data.billing_type || undefined,
      billing_frequency: data.billing_frequency || undefined,
      ...partyPayload(data),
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
    if (!formData.client_id || !formData.name || !formData.bu_id) {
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

  // The member count in the list lands on the team tab; the row itself opens the overview.
  const handleViewDetail = useCallback(async (project: Project, tab: 'overview' | 'team' = 'overview') => {
    try {
      const res = await projectApi.get(project.id)
      if (res.success && res.data) {
        setSelectedProject(res.data)
        setDetailTab(tab)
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
    const matchedOwner = project.owner
      ? owners.find((o) => o.id === project.owner!.id) ?? { id: project.owner.id, name: project.owner.name, employee_no: project.owner.employee_no }
      : null
    const matchedPm = project.project_manager
      ? owners.find((o) => o.id === project.project_manager!.id) ?? { id: project.project_manager.id, name: project.project_manager.name, employee_no: project.project_manager.employee_no }
      : null
    const resolvedBuId = project.bu_id ?? project.bu?.id
    setFormData({
      client_id: String(project.client_id),
      name: project.name,
      code: project.code || '',
      description: project.description || '',
      owner: matchedOwner,
      project_manager: matchedPm,
      bu_id: resolvedBuId ? String(resolvedBuId) : '',
      // A BU the project already has is a decision someone made; changing the owner must not infer a new one.
      bu_manually_set: !!resolvedBuId,
      client_owner_name: project.client_owner_name || '',
      client_owner_phone: project.client_owner_phone || '',
      status: project.status,
      start_date: dateOnly(project.start_date),
      end_date: dateOnly(project.end_date),
      estimated_end_date: dateOnly(project.estimated_end_date),
      billing_type: project.billing_type || '',
      billing_frequency: project.billing_frequency || '',
      invoice_party: project.invoice_party ?? null,
      invoice_party_new: null,
    })
    setEditModalVisible(true)
  }, [owners])

  const updateMutation = useMutation({
    // Status changes go through the dedicated endpoint (transition rules + audit log),
    // only after the regular update succeeded and only when the status was changed.
    mutationFn: async ({ project, data }: { project: Project; data: ProjectFormData }) => {
      await projectApi.update(project.id, {
        name: data.name,
        code: data.code || undefined,
        description: data.description || undefined,
        owner_id: data.owner?.id ?? 0,
        project_manager_id: data.project_manager?.id ?? 0,
        bu_id: data.bu_id ? Number(data.bu_id) : undefined,
        client_owner_name: data.client_owner_name.trim(),
        client_owner_phone: data.client_owner_phone.trim(),
        start_date: data.start_date || undefined,
        end_date: data.end_date || undefined,
        estimated_end_date: data.estimated_end_date || undefined,
        billing_type: data.billing_type || undefined,
        billing_frequency: data.billing_frequency || undefined,
        // The form is prefilled with the project's entity, so an empty picker means "no entity" here, not "unchanged".
        ...partyPayload(data),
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
      if (detailDrawerOpen && selectedProject?.id === project.id) {
        handleViewDetail(project)
      }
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
    if (!selectedProject || !formData.name || !formData.bu_id) {
      toast.error(t('common.toast.requiredFields'))
      return
    }
    updateMutation.mutate({ project: selectedProject, data: formData })
  }

  // Every stint of the project, not only the active ones: a project also holds people who are planned,
  // paused or gone, and a manager who cannot see them cannot tell a free seat from an ended stint.
  const { data: membersData, isFetching: membersLoading } = useQuery({
    queryKey: ['allocations', 'assignments', { project_id: selectedProject?.id }],
    queryFn: () => allocationApi.listAssignments({ project_id: selectedProject!.id, page_size: 200 }),
    enabled: detailDrawerOpen && detailTab === 'team' && !!selectedProject,
  })
  const members = membersData?.success ? membersData.data.items : []
  const memberQuery = memberSearch.trim().toLowerCase()
  const visibleMembers = memberQuery
    ? members.filter((m) =>
        [m.employee?.name, m.employee?.employee_no, m.external_employee_no]
          .some((v) => v?.toLowerCase().includes(memberQuery)),
      )
    : members
  const memberGroups = MEMBER_STATUSES
    .map((status) => ({ status, rows: visibleMembers.filter((m) => m.status === status) }))
    .filter((g) => g.rows.length > 0)
  const activeMembers = visibleMembers.filter((m) => m.status === 'active')

  const renderMemberRow = (m: ProjectAssignment) => {
    const noteSummary = m.latest_tracking_note || ''
    const noteCount = m.tracking_note_count ?? 0
    return (
      <TableRow key={m.id} hover>
        <TableCell>{m.employee?.name ?? '-'}</TableCell>
        <TableCell>
          <Box>
            <Typography variant="body2">{m.employee?.employee_no ?? '-'}</Typography>
            {m.external_employee_no && (
              <Typography variant="caption" color="text.secondary">
                {t('project.members.externalEmployeeNo')}: {m.external_employee_no}
              </Typography>
            )}
          </Box>
        </TableCell>
        <TableCell>
          {[m.role, m.project_level].filter(Boolean).join(' / ') || '-'}
        </TableCell>
        <TableCell>
          <Box>
            <Typography variant="body2">
              {[m.business_domain, m.client_contact].filter(Boolean).join(' · ') || '-'}
            </Typography>
            {m.mentor_name && (
              <Typography variant="caption" color="text.secondary">
                {t('project.members.mentorName')}: {m.mentor_name}
              </Typography>
            )}
          </Box>
        </TableCell>
        <TableCell>
          {((m.project_certifications && m.project_certifications.length > 0) ||
            (m.client_certifications && m.client_certifications.length > 0)) ? (
            <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
              {(m.project_certifications || []).map((c) => (
                <Chip
                  key={`p-${c.id}`}
                  size="small"
                  color="secondary"
                  variant="outlined"
                  label={c.level}
                />
              ))}
              {(m.client_certifications || []).map((c) => (
                <Chip
                  key={`c-${c.id}`}
                  size="small"
                  color="primary"
                  variant="outlined"
                  label={c.level}
                />
              ))}
            </Box>
          ) : '-'}
        </TableCell>
        <TableCell align="right">{m.allocation_pct}%</TableCell>
        <TableCell>{formatDate(m.join_date)}</TableCell>
        <TableCell>
          {m.status === 'left'
            ? formatDate(m.leave_date)
            : m.planned_leave
              ? t('project.members.plannedOn', { date: formatDate(m.planned_leave) })
              : t('project.members.openEnded')}
        </TableCell>
        <TableCell sx={{ maxWidth: 220 }}>
          {noteSummary || noteCount > 0 ? (
            <Tooltip title={noteSummary}>
              <Box
                onClick={() => setEditingMember({ assignment: m, tab: 1 })}
                sx={{ cursor: 'pointer', display: 'flex', alignItems: 'center', gap: 0.5 }}
              >
                {noteCount > 0 && (
                  <Chip size="small" label={noteCount} color="primary" variant="outlined" sx={{ height: 20, fontSize: '0.7rem' }} />
                )}
                <Typography variant="caption" noWrap sx={{ maxWidth: 160 }}>
                  {noteSummary}
                </Typography>
              </Box>
            </Tooltip>
          ) : '-'}
        </TableCell>
        <TableCell align="right" sx={{ whiteSpace: 'nowrap' }}>
          <Tooltip title={t('project.members.editAndTrack')}>
            <IconButton
              size="small"
              color="primary"
              aria-label={`${t('project.members.editAndTrack')} ${m.employee?.name ?? ''}`}
              onClick={() => setEditingMember({ assignment: m, tab: 0 })}
            >
              <EditIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {m.status === 'active' && canRemoveMember && (
            <Tooltip title={t('project.members.leave')}>
              <IconButton size="small" color="error" aria-label={`${t('project.members.leave')} ${m.employee?.name ?? ''}`} onClick={() => setRemoving(m)}>
                <LeaveIcon fontSize="small" />
              </IconButton>
            </Tooltip>
          )}
        </TableCell>
      </TableRow>
    )
  }

  const editStatusOptions = selectedProject ? [selectedProject.status, ...(statusTransitions[selectedProject.status] || [])] : []

  const columns: GridColDef[] = useMemo(() => [
    { field: 'code', headerName: t('project.column.code'), width: 100, valueGetter: (value) => value || '-' },
    { field: 'name', headerName: t('project.column.name'), flex: 1.5, minWidth: 160 },
    {
      field: 'client',
      headerName: t('project.column.client'),
      flex: 1,
      minWidth: 120,
      sortable: false,
      valueGetter: (_, row) => row.client?.name || '-',
    },
    {
      field: 'bu',
      headerName: t('project.column.bu'),
      width: 110,
      sortable: false,
      valueGetter: (_, row) => row.bu?.name || '-',
    },
    {
      field: 'status',
      headerName: t('common.label.status'),
      width: 96,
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
      headerName: t('project.column.owner'),
      width: 96,
      sortable: false,
      valueGetter: (_, row) => row.owner?.name || '-',
    },
    {
      field: 'project_manager',
      headerName: t('project.column.projectManager'),
      width: 96,
      sortable: false,
      valueGetter: (_, row) => row.project_manager?.name || '-',
    },
    {
      field: 'client_owner',
      headerName: t('project.column.clientOwner'),
      width: 110,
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
      width: 72,
      sortable: false,
      align: 'center',
      headerAlign: 'center',
      renderCell: (params) => (
        <Tooltip title={t('project.members.view')}>
          <Link
            component="button"
            underline="hover"
            onClick={(e) => {
              e.stopPropagation()
              setMemberSearch('')
              handleViewDetail(params.row as Project, 'team')
            }}
          >
            {params.value ?? 0}
          </Link>
        </Tooltip>
      ),
    },
    { field: 'start_date', headerName: t('project.column.startDate'), width: 105, valueGetter: (value) => dateOnly(value) || '-' },
    { field: 'end_date', headerName: t('project.column.endDate'), width: 105, valueGetter: (value) => dateOnly(value) || '-' },
    ...((canEdit || canDelete) ? [{
      field: 'actions',
      headerName: t('common.label.actions'),
      width: canEdit && canDelete ? 108 : canEdit ? 80 : 56,
      sortable: false,
      renderCell: (params) => {
        const row = params.row as Project
        const allowedTransitions = statusTransitions[row.status] || []
        return (
          <Box sx={{ display: 'flex', alignItems: 'center', height: '100%' }}>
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
    } satisfies GridColDef] : []),
  ], [t, projectStatusText, canEdit, canDelete, handleEdit, handleStatusMenuOpen, handleViewDetail])

  return (
    <ListPageShell
      actions={
        <>
          <Tooltip title={t('common.action.refresh')}>
            <IconButton size="small" onClick={invalidateProjects} aria-label={t('common.action.refresh')}>
              <RefreshIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          <Button variant="outlined" startIcon={<DownloadIcon />} onClick={handleExport} disabled={exporting}>{t('common.action.export')}</Button>
          {canCreate && (
            <>
              <Button variant="outlined" startIcon={<UploadIcon />} onClick={openImport}>{t('project.action.import')}</Button>
              <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateModalVisible(true)}>{t('project.action.create')}</Button>
            </>
          )}
        </>
      }
      filters={
        <>
          <TextField
            placeholder={t('project.filter.searchName')}
            size="small"
            value={searchName}
            onChange={(e) => { setSearchName(e.target.value); resetPage() }}
            sx={{ width: 180 }}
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
          <FormControl size="small" sx={{ width: 140 }}>
            <InputLabel>{t('project.field.client')}</InputLabel>
            <Select value={filterClientId} label={t('project.field.client')} onChange={(e) => { setFilterClientId(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {clients.map((c) => (
                <MenuItem key={c.id} value={String(c.id)}>{c.name}</MenuItem>
              ))}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ width: 120 }}>
            <InputLabel>{t('project.field.bu')}</InputLabel>
            <Select value={filterBuId} label={t('project.field.bu')} onChange={(e) => { setFilterBuId(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {buOptions.map((bu) => (
                <MenuItem key={bu.id} value={String(bu.id)}>{bu.name}</MenuItem>
              ))}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ width: 110 }}>
            <InputLabel>{t('common.label.status')}</InputLabel>
            <Select value={filterStatus} label={t('common.label.status')} onChange={(e) => { setFilterStatus(e.target.value); resetPage() }}>
              <MenuItem value="">{t('common.option.all')}</MenuItem>
              {Object.entries(projectStatusText).map(([value, label]) => (
                <MenuItem key={value} value={value}>{label}</MenuItem>
              ))}
            </Select>
          </FormControl>
        </>
      }
    >
      <DataTable
        rows={projects}
        columns={columns}
        onRowClick={({ row }) => handleViewDetail(row as Project)}
        rowCount={total}
        paginationMode="server"
        paginationModel={paginationModel}
        onPaginationModelChange={setPaginationModel}
        sortingMode="server"
        sortModel={sortModel}
        onSortModelChange={(model) => { setSortModel(model); setPaginationModel(m => ({ ...m, page: 0 })) }}
        loading={loading}
      />

      {/* Create Dialog */}
      <Dialog open={createModalVisible} onClose={() => setCreateModalVisible(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('project.dialog.create')}</DialogTitle>
        <DialogContent>
          <ProjectFormFields
            formData={formData}
            onChange={setFormData}
            clients={clients}
            owners={owners}
            buOptions={buOptions}
            deptToBuMap={deptToBuMap}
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
      <Dialog open={editModalVisible} onClose={() => setEditModalVisible(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('project.dialog.edit')}</DialogTitle>
        <DialogContent>
          <ProjectFormFields
            formData={formData}
            onChange={setFormData}
            clients={clients}
            owners={owners}
            buOptions={buOptions}
            deptToBuMap={deptToBuMap}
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

      <AssignmentProfileDialog
        assignment={editingMember?.assignment ?? null}
        projectName={selectedProject?.name}
        initialTab={editingMember?.tab ?? 0}
        onClose={() => setEditingMember(null)}
      />

      <RemoveAssignmentDialog assignment={removing} projectName={selectedProject?.name} onClose={() => setRemoving(null)} onDone={() => setRemoving(null)} />
      <JoinProjectDialog employee={joining} project={joiningProject} onClose={() => setJoining(null)} onDone={() => setJoining(null)} />

      {/* Internal Resource Match Dialog */}
      <Dialog open={linkDialogOpen} onClose={() => setLinkDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{t('projectLink.linkInvoicesTitle', { name: selectedProject?.name })}</DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>{t('projectLink.linkInvoicesHint')}</Typography>
          <TextField
            size="small" fullWidth placeholder={t('projectLink.linkInvoicesSearch')} value={linkKeyword}
            onChange={(e) => setLinkKeyword(e.target.value)} sx={{ mb: 2 }}
            slotProps={{ input: { startAdornment: <InputAdornment position="start"><SearchIcon /></InputAdornment> } }}
          />
          <Autocomplete
            multiple
            loading={linkCandidatesFetching}
            options={linkCandidates}
            value={linkPicked}
            onChange={(_, v) => setLinkPicked(v)}
            getOptionLabel={(inv) => inv.invoice_no}
            isOptionEqualToValue={(a, b) => a.id === b.id}
            noOptionsText={t('projectLink.linkInvoicesEmpty')}
            renderOption={(props, inv) => {
              const { key, ...rest } = props
              return (
                <li key={key} {...rest}>
                  <Box sx={{ minWidth: 0 }}>
                    <Typography variant="body2" noWrap>{inv.invoice_no} · {inv.bill_to_name}</Typography>
                    <Typography variant="caption" color="text.secondary" noWrap component="div">
                      {dateOnly(inv.invoice_date)} · {inv.currency} {inv.total}
                      {inv.project_name ? ` · ${t('projectLink.linkInvoicesLinked', { project: inv.project_name })}` : ''}
                    </Typography>
                  </Box>
                </li>
              )
            }}
            renderInput={(params) => <TextField {...params} size="small" label={t('invoice.field.project')} placeholder={linkPicked.length ? '' : t('invoice.column.invoiceNo')} />}
          />
          {linkCandidateTotal > linkCandidates.length && (
            <Typography variant="caption" color="text.secondary" sx={{ mt: 1, display: 'block' }}>
              {t('projectLink.linkInvoicesMore', { total: linkCandidateTotal, shown: linkCandidates.length })}
            </Typography>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setLinkDialogOpen(false)}>{t('common.action.cancel')}</Button>
          <Button
            variant="contained"
            disabled={linkPicked.length === 0 || linkInvoicesMutation.isPending}
            onClick={() => linkInvoicesMutation.mutate(linkPicked.map((inv) => inv.id))}
          >
            {t('common.action.save')}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={matchDialogOpen} onClose={() => setMatchDialogOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>
          {t('projectLink.matchDialogTitle', { name: selectedProject?.name ?? '' })}
        </DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 1.5 }}>
            {t('projectLink.matchDialogHint')}
          </Typography>
          <Box sx={{ display: 'flex', gap: 1, mb: 2, alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap' }}>
            <TextField
              size="small"
              placeholder={t('employee.field.techStack')}
              value={matchTechFilter}
              onChange={(e) => setMatchTechFilter(e.target.value)}
              sx={{ minWidth: 260 }}
            />
            {canRecruit && selectedProject && (
              <Button
                size="small"
                variant="outlined"
                color="secondary"
                startIcon={<RecruitIcon fontSize="small" />}
                onClick={() => {
                  const p = selectedProject
                  setMatchDialogOpen(false)
                  if (p) {
                    navigate(`/hr/jobs?new_job=1&project_id=${p.id}&title=${encodeURIComponent(p.name)}`)
                  }
                }}
              >
                {t('projectLink.createRecruitJob')}
              </Button>
            )}
          </Box>
          {availablePool.length === 0 ? (
            <Typography color="text.secondary" sx={{ py: 3, textAlign: 'center' }}>
              {t('projectLink.noMatchingEmployees')}
            </Typography>
          ) : (
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>{t('project.members.employee')}</TableCell>
                  <TableCell>{t('employee.field.position')}</TableCell>
                  <TableCell>{t('employee.field.techStack')}</TableCell>
                  <TableCell align="right">{t('project.members.pct')}</TableCell>
                  {canAllocate && <TableCell align="right">{t('common.label.actions')}</TableCell>}
                </TableRow>
              </TableHead>
              <TableBody>
                {availablePool.slice(0, 30).map(({ emp, usedPct, availPct }) => (
                  <TableRow key={emp.id} hover>
                    <TableCell>
                      <Typography variant="body2" sx={{ fontWeight: 500 }}>
                        {emp.name}
                      </Typography>
                      <Typography variant="caption" color="text.secondary">
                        {emp.employee_no}
                      </Typography>
                    </TableCell>
                    <TableCell>{emp.position || '-'}</TableCell>
                    <TableCell>
                      <Box sx={{ display: 'flex', gap: 0.5, flexWrap: 'wrap' }}>
                        {(emp.tech_stack ?? []).slice(0, 3).map((ts) => (
                          <Chip key={ts} size="small" label={ts} variant="outlined" />
                        ))}
                      </Box>
                    </TableCell>
                    <TableCell align="right">
                      <Typography variant="caption" color="text.secondary" sx={{ mr: 1 }}>
                        {t('projectLink.currentPct', { pct: usedPct })}
                      </Typography>
                      <Chip size="small" color="success" label={t('projectLink.availablePct', { pct: availPct })} />
                    </TableCell>
                    {canAllocate && (
                      <TableCell align="right">
                        <Button
                          size="small"
                          variant="contained"
                          onClick={() => setJoining({ id: emp.id, name: emp.name })}
                        >
                          {t('projectLink.quickAssign')}
                        </Button>
                      </TableCell>
                    )}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setMatchDialogOpen(false)}>{t('common.action.close')}</Button>
        </DialogActions>
      </Dialog>

      {/* Status Change Menu */}
      <Menu
        anchorEl={statusMenuAnchor}
        open={!!statusMenuAnchor}
        onClose={handleStatusMenuClose}
      >
        {statusChangeProject && statusTransitions[statusChangeProject.status]?.map((newStatus) => {
          const tone = projectStatusColors[newStatus]
          const dotColor = !tone || tone === 'default' ? 'text.disabled' : `${tone}.main`
          return (
            <MenuItem key={newStatus} onClick={() => {
              setSelectedProject(statusChangeProject)
              handleStatusChange(newStatus)
            }}>
              <ListItemIcon sx={{ minWidth: 24 }}>
                <Box
                  component="span"
                  data-testid={`status-dot-${newStatus}`}
                  sx={{ width: 8, height: 8, borderRadius: '50%', bgcolor: dotColor, display: 'inline-block' }}
                />
              </ListItemIcon>
              <ListItemText>{projectStatusText[newStatus]}</ListItemText>
            </MenuItem>
          )
        })}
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
      <DetailDrawer
        open={detailDrawerOpen}
        onClose={() => setDetailDrawerOpen(false)}
        title={selectedProject ? t('project.detail.title', { name: selectedProject.name }) : ''}
        size={detailTab === 'team' ? 'xl' : 'md'}
        actions={selectedProject && canEdit && (
          <>
            <IconButton size="small" onClick={() => handleEdit(selectedProject)} title={t('common.action.edit')}>
              <EditIcon fontSize="small" />
            </IconButton>
            {statusTransitions[selectedProject.status]?.length > 0 && (
              <IconButton size="small" onClick={(e) => handleStatusMenuOpen(e, selectedProject)} title={t('project.action.changeStatus')}>
                <SwapIcon fontSize="small" />
              </IconButton>
            )}
          </>
        )}
      >
        {selectedProject && (
          <>
            <Tabs
              value={detailTab}
              onChange={(_, v: 'overview' | 'team') => setDetailTab(v)}
              sx={{ mb: 2, borderBottom: '1px solid', borderColor: 'divider', minHeight: 40, '& .MuiTab-root': { minHeight: 40, py: 0 } }}
            >
              <Tab value="overview" label={t('project.detail.tabOverview')} />
              <Tab value="team" label={t('project.detail.tabTeam')} />
            </Tabs>

            {detailTab === 'overview' && (
              <>
                <DetailSection title={t('project.detail.basicSection')}>
                  <DetailField label={detailLabel('code')}>{selectedProject.code}</DetailField>
                  <DetailField label={detailLabel('client')}>{selectedProject.client?.name}</DetailField>
                  <DetailField label={detailLabel('bu')}>{selectedProject.bu?.name}</DetailField>
                  <DetailField label={detailLabel('status')}>
                    <Chip
                      label={projectStatusText[selectedProject.status] || selectedProject.status}
                      color={projectStatusColors[selectedProject.status] || 'default'}
                      size="small"
                    />
                  </DetailField>
                  <DetailField label={detailLabel('owner')}>{selectedProject.owner?.name}</DetailField>
                  <DetailField label={detailLabel('projectManager')}>{selectedProject.project_manager?.name}</DetailField>
                  <DetailField label={detailLabel('clientOwner')}>
                    {selectedProject.client_owner_name
                      ? `${selectedProject.client_owner_name}${selectedProject.client_owner_phone ? ` (${selectedProject.client_owner_phone})` : ''}`
                      : null}
                  </DetailField>
                  <DetailField label={detailLabel('phase')}>{selectedProject.phase}</DetailField>
                </DetailSection>

                <DetailSection title={t('project.detail.scheduleSection')}>
                  <DetailField label={detailLabel('startDate')}>{dateOnly(selectedProject.start_date)}</DetailField>
                  <DetailField label={detailLabel('endDate')}>{dateOnly(selectedProject.end_date)}</DetailField>
                  <DetailField label={detailLabel('estEndDate')}>{dateOnly(selectedProject.estimated_end_date)}</DetailField>
                  {selectedProject.contract_amount != null && (
                    <DetailField label={detailLabel('contractAmount')}>{selectedProject.contract_amount}</DetailField>
                  )}
                  <DetailField label={detailLabel('billingType')}>{selectedProject.billing_type ? t(`project.billingType.${selectedProject.billing_type}`, { defaultValue: selectedProject.billing_type }) : null}</DetailField>
                  <DetailField label={detailLabel('billingFreq')}>{selectedProject.billing_frequency ? t(`project.billingFrequency.${selectedProject.billing_frequency}`, { defaultValue: selectedProject.billing_frequency }) : null}</DetailField>
                </DetailSection>

                {selectedProject.description && (
                  <DetailSection title={t('project.detail.descriptionSection')}>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedProject.description}</Typography>
                  </DetailSection>
                )}
                {selectedProject.notes && (
                  <DetailSection title={t('project.detail.notes')}>
                    <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>{selectedProject.notes}</Typography>
                  </DetailSection>
                )}

                {/* Resource Matching & Recruitment Linkage */}
                <DetailSection title={t('projectLink.matchInternal')}>
                  <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }}>
                    <Button
                      size="small"
                      variant="outlined"
                      startIcon={<MatchIcon fontSize="small" />}
                      onClick={() => setMatchDialogOpen(true)}
                    >
                      {t('projectLink.matchInternal')}
                    </Button>
                    {canRecruit && (
                      <Button
                        size="small"
                        variant="outlined"
                        color="secondary"
                        startIcon={<RecruitIcon fontSize="small" />}
                        onClick={() =>
                          navigate(
                            `/hr/jobs?new_job=1&project_id=${selectedProject.id}&title=${encodeURIComponent(selectedProject.name)}`,
                          )
                        }
                      >
                        {t('projectLink.createRecruitJob')}
                      </Button>
                    )}
                  </Box>
                </DetailSection>

                {/* Invoicing Linkage */}
                {canInvoice && (
                  <DetailSection title={t('projectLink.invoiceSection')}>
                    <DetailField label={detailLabel('invoiceParty')}>
                      {selectedProject.invoice_party
                        ? `${selectedProject.invoice_party.name}${selectedProject.invoice_party.address ? ` · ${selectedProject.invoice_party.address.split('\n')[0]}` : ''}`
                        : null}
                    </DetailField>
                    {!selectedProject.invoice_party && (
                      <Typography variant="body2" color="warning.main" sx={{ mb: 1 }}>
                        {t('projectLink.noInvoiceParty')}
                      </Typography>
                    )}
                    <Box sx={{ mb: 1, mt: 1, display: 'flex', gap: 1, flexWrap: 'wrap' }}>
                      <Button
                        size="small"
                        variant="contained"
                        startIcon={<InvoiceIcon fontSize="small" />}
                        onClick={() => navigate(`/tools/invoice?project_id=${selectedProject.id}`)}
                      >
                        {t('projectLink.createInvoice')}
                      </Button>
                      {canLinkInvoices && (
                        <Button size="small" variant="outlined" startIcon={<LinkIcon fontSize="small" />} onClick={openLinkDialog}>
                          {t('projectLink.linkInvoices')}
                        </Button>
                      )}
                    </Box>
                    {projectInvoices.length === 0 ? (
                      <Typography variant="body2" color="text.secondary">
                        {t('projectLink.noProjectInvoices')}
                      </Typography>
                    ) : (
                      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.75 }}>
                        {projectInvoices.slice(0, 5).map((inv) => (
                          <Box
                            key={inv.id}
                            sx={{
                              p: 1,
                              borderRadius: 1,
                              border: '1px solid',
                              borderColor: 'divider',
                              display: 'flex',
                              alignItems: 'center',
                              justifyContent: 'space-between',
                              gap: 1,
                            }}
                          >
                            <Box sx={{ minWidth: 0 }}>
                              <Typography variant="body2" sx={{ fontWeight: 600 }} noWrap>
                                {inv.invoice_no}
                              </Typography>
                              <Typography variant="caption" color="text.secondary">
                                {dateOnly(inv.invoice_date)} · {inv.bill_to_name}
                              </Typography>
                            </Box>
                            <Chip size="small" variant="outlined" label={`${inv.currency} ${inv.total}`} />
                          </Box>
                        ))}
                      </Box>
                    )}
                  </DetailSection>
                )}

                {/* Status History Timeline */}
                <DetailSection title={t('project.detail.statusHistory')}>
                  {statusLogs.length > 0 ? (
                    <Timeline position="left" sx={{ m: 0, p: 0, '& .MuiTimelineItem-root': { minHeight: 40 } }}>
                      {statusLogs.map((log, index) => (
                        <TimelineItem key={log.id}>
                          <TimelineSeparator>
                            <TimelineDot color={index === 0 ? 'primary' : 'grey'} />
                            {index < statusLogs.length - 1 && <TimelineConnector />}
                          </TimelineSeparator>
                          <TimelineContent sx={{ py: 0.5 }}>
                            <Typography variant="body2" component="div">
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
                </DetailSection>
              </>
            )}

            {detailTab === 'team' && (
              <Box>
                <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', mb: 1.5 }}>
                  <TextField
                    size="small"
                    fullWidth
                    placeholder={t('project.members.searchPlaceholder')}
                    value={memberSearch}
                    onChange={(e) => setMemberSearch(e.target.value)}
                    slotProps={{ input: { startAdornment: <SearchIcon fontSize="small" sx={{ mr: 1, color: 'text.secondary' }} /> } }}
                  />
                  {canAllocate && (
                    <Button
                      size="small"
                      variant="outlined"
                      startIcon={<MatchIcon fontSize="small" />}
                      onClick={() => setMatchDialogOpen(true)}
                      sx={{ whiteSpace: 'nowrap' }}
                    >
                      {t('projectLink.matchInternal')}
                    </Button>
                  )}
                </Box>
                {!membersLoading && members.length === 0 ? (
                  <Typography color="text.secondary" sx={{ py: 3, textAlign: 'center' }}>{t('project.members.empty')}</Typography>
                ) : (
                  <>
                    <Typography variant="body2" color="text.secondary" sx={{ mb: 1 }}>
                      {t('project.members.total', { count: activeMembers.length, fte: (activeMembers.reduce((n, m) => n + m.allocation_pct, 0) / 100).toFixed(1) })}
                    </Typography>
                    {!membersLoading && memberGroups.length === 0 ? (
                      <Typography color="text.secondary" sx={{ py: 3, textAlign: 'center' }}>{t('project.members.noMatch')}</Typography>
                    ) : (
                      <TableContainer sx={{ overflowX: 'auto' }}>
                        <Table size="small" sx={{ minWidth: 1000 }}>
                          <TableHead>
                            <TableRow>
                              <TableCell>{t('project.members.employee')}</TableCell>
                              <TableCell>{t('project.members.employeeNo')}</TableCell>
                              <TableCell>{t('project.members.role')} / {t('project.members.level')}</TableCell>
                              <TableCell>{t('project.members.businessDomain')} / {t('project.members.clientContact')}</TableCell>
                              <TableCell>{t('project.members.certifications')}</TableCell>
                              <TableCell align="right">{t('project.members.pct')}</TableCell>
                              <TableCell>{t('project.members.joinDate')}</TableCell>
                              <TableCell>{t('project.members.endDate')}</TableCell>
                              <TableCell>{t('project.members.trackingNotes')}</TableCell>
                              <TableCell align="right">{t('project.members.actions')}</TableCell>
                            </TableRow>
                          </TableHead>
                          <TableBody>
                            {memberGroups.map((group) => (
                              <Fragment key={group.status}>
                                <TableRow>
                                  <TableCell colSpan={10} sx={{ py: 0.5, bgcolor: 'action.hover' }}>
                                    <Typography variant="caption" sx={{ fontWeight: 600 }}>
                                      {t(MEMBER_GROUP_LABEL[group.status])} · {group.rows.length}
                                    </Typography>
                                  </TableCell>
                                </TableRow>
                                {group.rows.map(renderMemberRow)}
                              </Fragment>
                            ))}
                          </TableBody>
                        </Table>
                      </TableContainer>
                    )}
                  </>
                )}
              </Box>
            )}
          </>
        )}
      </DetailDrawer>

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
          { key: 'bu_name', zh: '所属BU', en: 'BU' },
          { key: 'description', zh: '描述', en: 'Description' },
          { key: 'phase', zh: '阶段', en: 'Phase' },
          { key: 'owner_employee_no', zh: '负责人工号', en: 'Owner Employee No' },
          { key: 'project_manager_employee_no', zh: '项目经理工号', en: 'PM Employee No' },
          { key: 'client_owner_name', zh: '甲方负责人', en: 'Client Owner' },
          { key: 'client_owner_phone', zh: '甲方负责人电话', en: 'Client Owner Phone' },
          { key: 'start_date', zh: '开始日期', en: 'Start Date' },
          { key: 'end_date', zh: '结束日期', en: 'End Date' },
          { key: 'estimated_end_date', zh: '预计结束日期', en: 'Estimated End Date' },
          { key: 'contract_amount', zh: '合同金额', en: 'Contract Amount' },
          { key: 'billing_type', zh: '结算方式', en: 'Billing Type' },
          { key: 'billing_frequency', zh: '结算频率', en: 'Billing Frequency' },
          { key: 'notes', zh: '备注', en: 'Notes' },
        ]}
        sampleExampleRow={['示例客户有限公司', '示例项目', 'PRJ001', 'BU2', '', 'in_progress', 'E0001', 'E0002', '张总监', '13900000000', '2026-01-01', '', '2026-12-31', '100000', '', '', '']}
      />
    </ListPageShell>
  )
}
